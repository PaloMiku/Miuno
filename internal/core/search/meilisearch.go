/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The limits of the requests to Meilisearch.
const (
	// meiliTimeout is the time a request may take. The search of a query is
	// expected to answer in milliseconds; the limit is the one of a server
	// that is slow rather than gone.
	meiliTimeout = 10 * time.Second
	// meiliAnswerLimit is the number of bytes of an answer that is read.
	// The search of a hundred notes is far below it, and a broken server
	// that answers with a stream is cut rather than read.
	meiliAnswerLimit = 8 << 20
	// meiliIndexSuffix is the suffix of the index of the notes. The upstream
	// backend names the index of the notes `${meilisearch.index}---notes`
	// (packages/backend/src/core/SearchService.ts), so that an operator may
	// share one server among several instances and tell the indexes apart.
	meiliIndexSuffix = "---notes"
)

// meiliSettings are the settings of the index of the notes.
//
// They are the ones of the upstream SearchService, in the order it writes
// them. The filterable attributes are the fields the filters of a search read
// (packages/backend/src/core/SearchService.ts).
var meiliSettings = map[string]any{
	"searchableAttributes": []string{"text", "cw"},
	"sortableAttributes":   []string{"createdAt"},
	"filterableAttributes": []string{"createdAt", "userId", "userHost", "channelId", "tags"},
	"typoTolerance":        map[string]any{"enabled": false},
	"pagination":           map[string]any{"maxTotalHits": 10000},
}

// meiliClient speaks the HTTP interface of Meilisearch.
//
// The port writes the requests itself rather than depending on a client of the
// server: the interface of the requests is the one of the official client, and
// the port needs four of them.
type meiliClient struct {
	baseURL string
	apiKey  string
	index   string
	http    *http.Client

	mu      sync.Mutex
	ready   bool
	readyAt time.Time
}

// meiliNote is one note of the index.
//
// The fields are the ones of the upstream index of the notes. A note that the
// callers cannot see is kept out of the search by the visibility rules of the
// database rather than by the index, because the index holds the notes of
// every account.
type meiliNote struct {
	ID        string   `json:"id"`
	CreatedAt int64    `json:"createdAt"`
	UserID    string   `json:"userId"`
	UserHost  *string  `json:"userHost"`
	ChannelID *string  `json:"channelId"`
	CW        *string  `json:"cw"`
	Text      *string  `json:"text"`
	Tags      []string `json:"tags"`
}

// meiliClients holds the clients of the process.
//
// A service of the search is built for every call of an endpoint, and a client
// that held a connection of its own would open a connection of the server for
// every call. The clients are kept by the address and the index of the server,
// so that the process opens the connections of one server once.
var meiliClients = struct {
	sync.Mutex
	byKey map[string]*meiliClient
}{byKey: map[string]*meiliClient{}}

// meiliOf returns the client of the configuration, or nil when the instance
// searches its notes with another backend.
func meiliOf(cfg *config.Config) *meiliClient {
	if cfg == nil || !cfg.SearchesWithMeilisearch() {
		return nil
	}

	scheme := "http"
	if cfg.Meilisearch.SSL {
		scheme = "https"
	}
	baseURL := scheme + "://" + cfg.Meilisearch.Host
	if cfg.Meilisearch.Port != "" {
		baseURL += ":" + cfg.Meilisearch.Port
	}
	index := cfg.Meilisearch.Index + meiliIndexSuffix

	key := baseURL + "\x00" + index

	meiliClients.Lock()
	defer meiliClients.Unlock()

	if client, ok := meiliClients.byKey[key]; ok {
		return client
	}

	client := &meiliClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  cfg.Meilisearch.APIKey,
		index:   index,
		http: &http.Client{
			Timeout: meiliTimeout,
			// A redirect is not followed: the address of the server is the
			// one of the operator, and a server that answers with the
			// address of another one is a server that the operator did not
			// name.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
	meiliClients.byKey[key] = client
	return client
}

// ensure makes the index and the settings of it.
//
// The index is made before the settings, because the settings of an index that
// does not exist are refused. The index of another instance is left alone: the
// answer that says it exists is the answer of a success.
//
// The settings are written again after an hour, so that an operator who
// changed them by hand is brought back to the settings the search reads
// (filterableAttributes and sortableAttributes are what the filters and the
// order of the search need).
func (c *meiliClient) ensure(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.ready && time.Since(c.readyAt) < time.Hour {
		return nil
	}
	c.ready = false

	// The index of an instance that already has one is left alone, and the
	// making of an index is waited for before the settings are written: the
	// settings of an index that is not there yet are refused, and the making
	// is queued rather than done before the answer of the server.
	status, answer, err := c.do(ctx, http.MethodGet, "/indexes/"+url.PathEscape(c.index), nil)
	if err != nil {
		return err
	}
	if status == http.StatusNotFound {
		body := map[string]string{"uid": c.index, "primaryKey": "id"}
		status, answer, err = c.do(ctx, http.MethodPost, "/indexes", body)
		if err != nil {
			return err
		}
		// 202 is the answer of a server that makes the index after it
		// answers, and 409 is the index that another node of the instance
		// made in between. Both are a success.
		if status != http.StatusCreated && status != http.StatusAccepted && status != http.StatusOK && status != http.StatusConflict {
			return fmt.Errorf("search: make the index %s: %s", c.index, answerText(answer))
		}
		if status != http.StatusConflict {
			if err := c.waitTask(ctx, taskUID(answer)); err != nil {
				// Two nodes of an instance may make the index at the
				// same time, and the task of the one that came second
				// fails with the name of the index.
				if !strings.Contains(strings.ToLower(err.Error()), "already exists") {
					return fmt.Errorf("search: wait for the index %s: %w", c.index, err)
				}
			}
		}
	} else if status != http.StatusOK {
		return fmt.Errorf("search: read the index %s: %s", c.index, answerText(answer))
	}

	status, answer, err = c.do(ctx, http.MethodPatch, "/indexes/"+url.PathEscape(c.index)+"/settings", meiliSettings)
	if err != nil {
		return err
	}
	if status != http.StatusAccepted && status != http.StatusOK {
		return fmt.Errorf("search: write the settings of the index %s: %s", c.index, answerText(answer))
	}

	// The settings are applied after the answer as well, and the search that
	// follows a start reads the filters that the settings name.
	if err := c.waitTask(ctx, taskUID(answer)); err != nil {
		return fmt.Errorf("search: wait for the settings of the index %s: %w", c.index, err)
	}

	c.ready = true
	c.readyAt = time.Now()
	return nil
}

// taskUID reads the number of the task of an answer.
//
// The answer of the server holds the number in `taskUid`, and an answer that
// holds no number is an answer of a server that did the work before it
// answered.
func taskUID(answer []byte) int64 {
	var task struct {
		TaskUID int64 `json:"taskUid"`
	}
	if err := json.Unmarshal(answer, &task); err != nil {
		return 0
	}
	return task.TaskUID
}

// waitTask waits for the task of the server to end.
//
// The server answers with a task rather than with the work of the task, and
// the work of the task is what the next request needs: the settings of an
// index that is not there yet, or a search that reads the settings of an index
// that is still being made. A task that fails is an error, because the caller
// asked for the work and the work did not happen.
func (c *meiliClient) waitTask(ctx context.Context, uid int64) error {
	if uid == 0 {
		return nil
	}

	for {
		status, answer, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/tasks/%d", uid), nil)
		if err != nil {
			return err
		}
		if status != http.StatusOK {
			return fmt.Errorf("read the task %d: %s", uid, answerText(answer))
		}

		var task struct {
			Status string `json:"status"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(answer, &task); err != nil {
			return fmt.Errorf("read the task %d: %w", uid, err)
		}

		switch task.Status {
		case "succeeded":
			return nil
		case "failed", "canceled":
			message := "the task did not say why"
			if task.Error != nil && task.Error.Message != "" {
				message = task.Error.Message
			}
			return fmt.Errorf("the task %d %s: %s", uid, task.Status, message)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// addDocuments writes notes to the index.
//
// Meilisearch answers with a task rather than with the written notes: the
// writing happens after the answer, and a failure of it is read in the task of
// the server rather than here.
func (c *meiliClient) addDocuments(ctx context.Context, notes []meiliNote) error {
	if err := c.ensure(ctx); err != nil {
		return err
	}

	status, answer, err := c.do(ctx, http.MethodPost,
		"/indexes/"+url.PathEscape(c.index)+"/documents?primaryKey=id", notes)
	if err != nil {
		return err
	}
	if status != http.StatusAccepted && status != http.StatusOK {
		return fmt.Errorf("search: index %d notes: %s", len(notes), answerText(answer))
	}
	return nil
}

// deleteDocument takes a note out of the index.
func (c *meiliClient) deleteDocument(ctx context.Context, id string) error {
	if err := c.ensure(ctx); err != nil {
		return err
	}

	status, answer, err := c.do(ctx, http.MethodDelete,
		"/indexes/"+url.PathEscape(c.index)+"/documents/"+url.PathEscape(id), nil)
	if err != nil {
		return err
	}
	if status != http.StatusAccepted && status != http.StatusOK && status != http.StatusNoContent {
		return fmt.Errorf("search: take the note %s out of the index: %s", id, answerText(answer))
	}
	return nil
}

// meiliHit is one note of the answer of a search.
type meiliHit struct {
	ID string `json:"id"`
}

// search asks the server for the notes that hold the text.
//
// The order is the one of the creation of the notes, the newest first, and the
// filter is the one the caller built out of its search.
func (c *meiliClient) search(ctx context.Context, query, filter string, limit int) ([]string, error) {
	if err := c.ensure(ctx); err != nil {
		return nil, err
	}

	body := map[string]any{
		"q":                    query,
		"sort":                 []string{"createdAt:desc"},
		"matchingStrategy":     "all",
		"attributesToRetrieve": []string{"id", "createdAt"},
		"limit":                limit,
	}
	if filter != "" {
		body["filter"] = filter
	}

	status, answer, err := c.do(ctx, http.MethodPost, "/indexes/"+url.PathEscape(c.index)+"/search", body)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("search: search the index %s: %s", c.index, answerText(answer))
	}

	var result struct {
		Hits []meiliHit `json:"hits"`
	}
	if err := json.Unmarshal(answer, &result); err != nil {
		return nil, fmt.Errorf("search: read the answer of the search: %w", err)
	}

	ids := make([]string, 0, len(result.Hits))
	for _, hit := range result.Hits {
		ids = append(ids, hit.ID)
	}
	return ids, nil
}

// do sends a request to the server and answers with the status and the body.
func (c *meiliClient) do(ctx context.Context, method, path string, body any) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, fmt.Errorf("search: write the request of Meilisearch: %w", err)
		}
		reader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return 0, nil, fmt.Errorf("search: make the request of Meilisearch: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("search: reach Meilisearch at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()

	answer, err := io.ReadAll(io.LimitReader(resp.Body, meiliAnswerLimit))
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("search: read the answer of Meilisearch: %w", err)
	}
	return resp.StatusCode, answer, nil
}

// answerText renders the answer of a failure.
func answerText(answer []byte) string {
	if len(answer) == 0 {
		return "no answer"
	}
	text := strings.TrimSpace(string(answer))
	if len(text) > 512 {
		text = text[:512] + "..."
	}
	return text
}

// meiliDocument renders a note as a document of the index.
func meiliDocument(n *sqlc.Note) meiliNote {
	var created int64
	if t, err := mid.ParseAID(n.ID); err == nil {
		created = t.UnixMilli()
	}

	tags := n.Tags
	if tags == nil {
		tags = []string{}
	}

	return meiliNote{
		ID:        n.ID,
		CreatedAt: created,
		UserID:    n.UserID,
		UserHost:  n.UserHost,
		ChannelID: n.ChannelID,
		CW:        n.CW,
		Text:      n.Text,
		Tags:      tags,
	}
}

// meiliIndexes reports whether the scope of the instance puts the note in the
// index.
//
// The rules are the ones of the upstream SearchService.indexNote: a note
// without text is not searched for, a note that is not public or home is not
// in the index, and the scope decides whether the notes of another instance
// are indexed with the notes of this one.
func meiliIndexes(cfg *config.Config, n *sqlc.Note) bool {
	if cfg == nil || !cfg.SearchesWithMeilisearch() || n == nil {
		return false
	}
	if n.Text == nil && n.CW == nil {
		return false
	}
	if n.Visibility != "public" && n.Visibility != "home" {
		return false
	}

	switch cfg.Meilisearch.Scope {
	case "global":
		return true
	case "local", "":
		return n.UserHost == nil
	default:
		// The scope of a list of hosts is not read by this port: the
		// configuration refuses it, and the search of an instance that
		// named it would otherwise index nothing without a word.
		return false
	}
}

// indexJob is a note that waits for the indexer.
type indexJob struct {
	cfg    *config.Config
	note   *sqlc.Note
	remove bool
}

// indexJobs carries the notes to the indexer.
//
// The note is indexed after the client of the caller is answered, because the
// upstream backend does not wait for the index either
// (packages/backend/src/core/NoteCreateService.ts). The buffer is bounded: a
// server that cannot keep up drops the note of the index rather than the
// memory of the instance, and the warning of the drop is what tells the
// operator to look at the server.
var (
	indexJobs   = make(chan indexJob, 1024)
	indexerOnce sync.Once
)

// IndexNote hands a note to the index of the instance.
func IndexNote(cfg *config.Config, n *sqlc.Note) {
	if !meiliIndexes(cfg, n) {
		return
	}
	enqueueIndex(indexJob{cfg: cfg, note: n})
}

// UnindexNote takes a note out of the index of the instance.
func UnindexNote(cfg *config.Config, n *sqlc.Note) {
	if cfg == nil || !cfg.SearchesWithMeilisearch() || n == nil {
		return
	}
	enqueueIndex(indexJob{cfg: cfg, note: n, remove: true})
}

// enqueueIndex hands a job to the indexer, which is started by the first job.
func enqueueIndex(job indexJob) {
	indexerOnce.Do(func() { go runIndexer() })

	select {
	case indexJobs <- job:
	default:
		slog.Warn("the queue of the search is full, and the note is not indexed", "note", job.note.ID)
	}
}

// PingMeilisearch tells whether the server of the search answers.
//
// The rule is the one of the upstream HealthServerService: the check of the
// instance asks the server of the search whether it is healthy, and an
// instance whose server is gone is an instance that cannot search.
func PingMeilisearch(ctx context.Context, cfg *config.Config) error {
	client := meiliOf(cfg)
	if client == nil {
		return nil
	}

	status, answer, err := client.do(ctx, http.MethodGet, "/health", nil)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("search: Meilisearch at %s answers %d: %s", client.baseURL, status, answerText(answer))
	}
	return nil
}

// Reindex writes every note of the instance to the index of the search.
//
// The command exists because the index of a server that was added to an
// instance that already holds notes is empty, and a search of the notes of
// such an instance finds nothing. The notes are read in the order of their
// identifiers, so that a large instance is written in batches rather than in
// one request, and the scope of the configuration decides whether the notes
// of another instance are written as well.
//
// The command writes the notes rather than the index: a note that is no
// longer in the database stays in the index until the operator makes the index
// again. The upstream backend has no command of its own for this; the port
// adds one, because the index of a server of its own is made by the port
// rather than by a statement of the documentation.
func Reindex(ctx context.Context, pool *db.Pool, cfg *config.Config, progress func(int)) (int, error) {
	client := meiliOf(cfg)
	if client == nil {
		return 0, fmt.Errorf("search: the configuration does not search the notes with Meilisearch")
	}
	if err := client.ensure(ctx); err != nil {
		return 0, err
	}

	// The notes of another instance are written only when the scope of the
	// instance is the whole of the instance, the way the index of a note is
	// written as it is made.
	localOnly := cfg.Meilisearch.Scope != "global"

	const batchSize = 500
	last := ""
	total := 0

	for {
		notes, err := sqlc.New(pool).SearchNotesToIndex(ctx, sqlc.SearchNotesToIndexParams{
			LastID:    last,
			LocalOnly: localOnly,
			Limit:     batchSize,
		})
		if err != nil {
			return total, fmt.Errorf("search: read the notes to index: %w", err)
		}

		documents := make([]meiliNote, 0, batchSize)
		for i := range notes {
			n := &notes[i]
			documents = append(documents, meiliDocument(n))
			last = n.ID
		}

		if len(documents) == 0 {
			return total, nil
		}

		if err := client.addDocuments(ctx, documents); err != nil {
			return total, err
		}
		total += len(documents)
		if progress != nil {
			progress(total)
		}
		if len(documents) < batchSize {
			return total, nil
		}
	}
}

// notesWithMeilisearch returns the notes that the server finds for the search.
//
// The server holds the index of the text, and the database holds the rules of
// who may see a note. The two are applied in the order the upstream backend
// applies them: the server names the notes, and the database answers with the
// ones of them that the caller may see
// (packages/backend/src/core/SearchService.ts, searchNoteByMeilisearch).
func (s *Service) notesWithMeilisearch(ctx context.Context, me *sqlc.User, opts NotesOptions) ([]*sqlc.Note, error) {
	client := meiliOf(s.cfg)
	if client == nil {
		return nil, nil
	}

	var visitorLocal bool
	if me == nil {
		instance, err := meta.Load(ctx, s.pool)
		if err != nil {
			return nil, err
		}
		switch instance.UGCVisibilityForVisitor {
		case "none":
			return nil, nil
		case "local":
			visitorLocal = true
		}
	}

	filter, err := meiliFilter(opts, visitorLocal)
	if err != nil {
		return nil, err
	}

	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}

	ids, err := client.search(ctx, opts.Query, filter, limit)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}

	none, local := false, false
	if me == nil {
		none, local, err = notequery.VisitorFlags(ctx, s.pool)
		if err != nil {
			return nil, err
		}
	}

	// The notes are read in the order of their identifiers, which is the
	// order of their creation, and the callers of the search read them in
	// that order.
	rows, err := s.queries.SearchNotesOfIDs(ctx, sqlc.SearchNotesOfIDsParams{
		IDs:          ids,
		MeID:         notequery.MeID(me),
		VisitorNone:  none,
		VisitorLocal: local,
		Limit:        int32(len(ids)),
	})
	if err != nil {
		return nil, err
	}
	return notePointers(rows), nil
}

// meiliFilter renders the filter of a search.
//
// The fields are the ones of the index of the notes, and the rules are the
// ones of the upstream SearchService.searchNoteByMeilisearch: the moments are
// read out of the identifiers of the pagination, and a visitor of an instance
// that shows its notes to the visitors of its own reads the notes of its own.
func meiliFilter(opts NotesOptions, visitorLocal bool) (string, error) {
	parts := make([]string, 0, 8)

	moment := func(name string, id *string, idOp string, at *time.Time, atOp string) error {
		if id != nil {
			t, err := mid.ParseAID(*id)
			if err != nil {
				return fmt.Errorf("search: read the moment of %s: %w", name, err)
			}
			parts = append(parts, fmt.Sprintf("(createdAt %s %d)", idOp, t.UnixMilli()))
			return nil
		}
		if at != nil {
			parts = append(parts, fmt.Sprintf("(createdAt %s %d)", atOp, at.UnixMilli()))
		}
		return nil
	}

	// The identifier wins over the moment, the way it does in the search of
	// the database. The operators are the ones of the upstream
	// searchNoteByMeilisearch: the moment of a range includes its end, and
	// the moment of an identifier does not.
	if err := moment("untilId", opts.UntilID, "<", opts.RangeEndAt, "<="); err != nil {
		return "", err
	}
	if err := moment("sinceId", opts.SinceID, ">", opts.RangeStartAt, ">="); err != nil {
		return "", err
	}

	if opts.UserID != nil {
		parts = append(parts, "(userId = "+meiliValue(*opts.UserID)+")")
	} else if opts.ChannelID != nil {
		parts = append(parts, "(channelId = "+meiliValue(*opts.ChannelID)+")")
	}

	if opts.Host != nil {
		if *opts.Host == "." {
			parts = append(parts, "(userHost IS NULL)")
		} else {
			parts = append(parts, "(userHost = "+meiliValue(*opts.Host)+")")
		}
	}

	if visitorLocal {
		parts = append(parts, "(userHost IS NULL)")
	}

	if len(parts) == 0 {
		return "", nil
	}
	return "(" + strings.Join(parts, " AND ") + ")", nil
}

// meiliValue renders a value of a filter.
//
// The rules are the ones of the upstream compileValue: the backslash and the
// quote are escaped, so that a value holds them as they are.
func meiliValue(value string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(value)
	return "'" + escaped + "'"
}

// runIndexer writes the notes to the index until the process ends.
func runIndexer() {
	for job := range indexJobs {
		ctx, cancel := context.WithTimeout(context.Background(), meiliTimeout)
		client := meiliOf(job.cfg)
		if client == nil {
			cancel()
			continue
		}

		var err error
		if job.remove {
			err = client.deleteDocument(ctx, job.note.ID)
		} else if meiliIndexes(job.cfg, job.note) {
			err = client.addDocuments(ctx, []meiliNote{meiliDocument(job.note)})
		}
		cancel()

		if err != nil {
			slog.Warn("the note is not written to the index of the search",
				"note", job.note.ID, "remove", job.remove, "error", err)
		}
	}
}
