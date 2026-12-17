/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Command perfseed writes a deterministic local-only data set for the
// performance baseline of the backend.
//
// The seed is deliberately independent of the port's domain packages: it
// writes the PostgreSQL tables that both Miuno and Misskey read, so the same
// accounts, follow graph, notes, reactions and notifications can be loaded
// into both schemas. It refuses to write into a database that already holds
// users, which keeps a benchmark from silently measuring a differently sized
// data set.
//
// Usage:
//
//	go run ./tools/perfseed -dsn postgres://.../miuno_perf_1k -users 1000 \
//	  -manifest .local/perf/results/seed-1k.json
package main

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // The benchmark fixture uses the legacy file digest required for compatibility.
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"math"
	"math/big"
	mathrand "math/rand"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const (
	// aidxEpoch is the Unix epoch of an AIDX in milliseconds.
	aidxEpoch int64 = 946684800000

	// aidxNode is the four-character node component of every identifier.
	aidxNode = "perf"

	// batchSize bounds the rows held in memory before a COPY is sent.
	batchSize = 5000

	// aidxCounterMax is the largest counter a four-character base36 AIDX
	// suffix holds.
	aidxCounterMax = int64(36*36*36*36 - 1)

	// followHub is the local account that receives a deterministic share of
	// the follow graph, and followHubEvery selects the accounts that follow
	// it. One of every account's follow slots is given to the hub so the
	// fixture has a large account with many followers at every preset scale.
	followHub      = 1
	followHubEvery = 1
)

// options holds the command line of the seed.
type options struct {
	dsn           string
	dsnFile       string
	users         int
	remoteUsers   int
	storageDir    string
	notesPerUser  int
	follows       int
	seed          int64
	baseTime      string
	preset        string
	notifications int
	writerTokens  int
	redisAddr     string
	redisDB       int
	redisFanout   bool
	redactTokens  bool
	manifest      string
}

// follow is one edge of the social graph.
type follow struct {
	follower int
	followee int
}

// note is the metadata the generator keeps for a synthetic note.
type note struct {
	id         string
	author     int
	visibility string
	at         time.Time
	files      []string
	visible    []string
}

// manifest is the machine-readable description of what the seed wrote.
type manifest struct {
	FormatVersion       int            `json:"formatVersion"`
	GeneratedAt         time.Time      `json:"generatedAt"`
	Database            string         `json:"database"`
	Seed                int64          `json:"seed"`
	BaseTime            time.Time      `json:"baseTime"`
	Users               int            `json:"users"`
	TotalAccounts       int            `json:"totalAccounts"`
	SystemAccounts      int            `json:"systemAccounts"`
	LocalUsers          int            `json:"localUsers"`
	RemoteUsers         int            `json:"remoteUsers"`
	Follows             int            `json:"follows"`
	FollowsPerUser      int            `json:"followsPerUser"`
	Notes               int            `json:"notes"`
	NotesPerUser        int            `json:"notesPerUser"`
	Reactions           int            `json:"reactions"`
	Notifications       int            `json:"notifications"`
	NotificationStorage string         `json:"notificationStorage"`
	FanoutTimeline      bool           `json:"fanoutTimeline"`
	Visibility          map[string]int `json:"visibility"`
	FollowerMin         int            `json:"followerMin"`
	FollowerMax         int            `json:"followerMax"`
	FollowerMean        float64        `json:"followerMean"`
	FollowerP50         int            `json:"followerP50"`
	FollowerP90         int            `json:"followerP90"`
	FollowerP99         int            `json:"followerP99"`
	HotUserID           string         `json:"hotUserId"`
	HotUsername         string         `json:"hotUsername"`
	HotUserFollowers    int            `json:"hotUserFollowers"`
	HotUserShare        float64        `json:"hotUserShare"`
	WriterUsername      string         `json:"writerUsername"`
	WriterToken         string         `json:"writerToken"`
	WriterTokens        []string       `json:"writerTokens"`
	WriterUserID        string         `json:"writerUserId"`
	TargetUsername      string         `json:"targetUsername"`
	TargetUserID        string         `json:"targetUserId"`
	TargetNoteID        string         `json:"targetNoteId"`
	TargetNoteIDs       []string       `json:"targetNoteIds"`
	ReactionNoteIDs     []string       `json:"reactionNoteIds"`
	DeepCursorID        string         `json:"deepCursorId"`
	DeepCursorMs        int64          `json:"deepCursorMs"`
	HomeCursorID        string         `json:"homeCursorId"`
	HomeCursorMs        int64          `json:"homeCursorMs"`
	DatasetMidCursorID  string         `json:"datasetMidCursorId"`
	DatasetMidCursorMs  int64          `json:"datasetMidCursorMs"`
	SearchQuery         string         `json:"searchQuery"`
	Scenario            string         `json:"scenario"`
	Preset              string         `json:"preset,omitempty"`
}

func main() {
	opts := options{}
	flag.StringVar(&opts.dsn, "dsn", "", "PostgreSQL DSN of an empty benchmark database (avoid for secrets)")
	flag.StringVar(&opts.dsnFile, "dsn-file", "", "read the PostgreSQL DSN from a mode-0600 file")
	flag.IntVar(&opts.users, "users", 1000, "number of local accounts")
	flag.IntVar(&opts.remoteUsers, "remote-users", 0, "number of synthetic remote accounts")
	flag.StringVar(&opts.storageDir, "storage", "", "isolated local storage directory; enables a shared file fixture")
	flag.IntVar(&opts.notesPerUser, "notes-per-user", 20, "notes written by each account")
	flag.IntVar(&opts.follows, "follows-per-user", 50, "accounts followed by each account")
	flag.Int64Var(&opts.seed, "seed", 20261129, "PRNG seed of the follow graph")
	flag.StringVar(&opts.baseTime, "base-time", "2026-03-01T12:00:00Z", "fixed RFC3339 base time for deterministic rows")
	flag.StringVar(&opts.preset, "preset", "", "dataset size preset: small, medium or large")
	flag.IntVar(&opts.notifications, "notifications", 20, "notifications written for the writer account")
	flag.IntVar(&opts.writerTokens, "writer-tokens", 256, "number of accounts whose tokens are put in the write pool")
	flag.StringVar(&opts.redisAddr, "redis", "", "Redis address for a Misskey notification stream; empty skips it")
	flag.IntVar(&opts.redisDB, "redis-db", 0, "Redis database for the Misskey notification stream")
	flag.BoolVar(&opts.redisFanout, "redis-fanout", false, "seed the Misskey home, local and user fanout timelines")
	flag.BoolVar(&opts.redactTokens, "redact-tokens", false, "omit synthetic writer tokens from the manifest and summary")
	flag.StringVar(&opts.manifest, "manifest", "", "path of the JSON manifest to write")
	flag.Parse()
	if opts.preset != "" {
		if err := applyPreset(&opts, opts.preset); err != nil {
			fatalf("%v", err)
		}
	}

	if opts.dsn != "" && opts.dsnFile != "" {
		fatalf("use only one of -dsn and -dsn-file")
	}
	if opts.dsnFile != "" {
		info, err := os.Lstat(opts.dsnFile)
		if err != nil {
			fatalf("stat -dsn-file: %v", err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			fatalf("-dsn-file must be a regular file, not a symlink")
		}
		if info.Mode().Perm()&0o077 != 0 {
			fatalf("-dsn-file must not be accessible by group or other users")
		}
		raw, err := os.ReadFile(opts.dsnFile)
		if err != nil {
			fatalf("read -dsn-file: %v", err)
		}
		opts.dsn = strings.TrimSpace(string(raw))
	}
	if opts.dsn == "" {
		fatalf("-dsn or -dsn-file is required")
	}
	if opts.users < 2 {
		fatalf("-users must be at least 2")
	}
	if opts.remoteUsers < 0 {
		fatalf("-remote-users must not be negative")
	}
	if opts.notesPerUser < 1 {
		fatalf("-notes-per-user must be positive")
	}
	if opts.follows < 0 || opts.follows >= opts.users {
		fatalf("-follows-per-user must be between 0 and users-1")
	}
	if opts.notifications < 0 {
		fatalf("-notifications must not be negative")
	}
	if opts.writerTokens < 1 || opts.writerTokens > opts.users {
		fatalf("-writer-tokens must be between 1 and users")
	}
	if opts.redisFanout && opts.redisAddr == "" {
		fatalf("-redis-fanout requires -redis")
	}

	derived := []struct {
		name  string
		count int64
	}{
		{"local accounts", int64(opts.users)},
		{"remote accounts", int64(opts.remoteUsers)},
		{"notes", int64(opts.users) * int64(opts.notesPerUser)},
		{"follows", int64(opts.users) * int64(opts.follows)},
		{"reactions", int64(opts.users) * int64(opts.notesPerUser) / 2},
	}
	for _, item := range derived {
		if item.count > aidxCounterMax {
			fatalf("%s (%d) exceed the four-character AIDX counter (%d)", item.name, item.count, aidxCounterMax)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	base := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	if opts.baseTime != "" {
		parsed, err := time.Parse(time.RFC3339, opts.baseTime)
		if err != nil {
			fatalf("read -base-time: %v", err)
		}
		base = parsed.UTC()
	}

	pool, err := pgxpool.New(ctx, opts.dsn)
	if err != nil {
		fatalf("connect: %v", err)
	}
	defer pool.Close()

	var nonSystemUsers, systemAccounts int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM "user" AS u
		WHERE NOT EXISTS (
			SELECT 1 FROM system_account AS s
			WHERE s."userId" = u.id
			  AND s.type IN ('actor', 'proxy', 'relay')
			  AND u.username = 'system.' || s.type
			  AND u.host IS NULL
		)
	`).Scan(&nonSystemUsers); err != nil {
		fatalf("count non-system users: %v", err)
	}
	if nonSystemUsers != 0 {
		fatalf("the database already holds %d non-system accounts; seed a fresh database", nonSystemUsers)
	}
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM system_account AS s
		JOIN "user" AS u ON u.id = s."userId"
		WHERE s.type IN ('actor', 'proxy', 'relay')
		  AND u.username = 'system.' || s.type
		  AND u.host IS NULL
	`).Scan(&systemAccounts); err != nil {
		fatalf("count built-in system accounts: %v", err)
	}

	var database string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&database); err != nil {
		fatalf("read the database name: %v", err)
	}

	start := time.Now()
	seed, err := writeSeed(ctx, pool, opts, base, database, systemAccounts)
	if err != nil {
		fatalf("%v", err)
	}
	seed.GeneratedAt = time.Now().UTC()
	if opts.redactTokens {
		seed.WriterToken = ""
		seed.WriterTokens = nil
	}

	if opts.manifest != "" {
		raw, err := json.MarshalIndent(seed, "", "  ")
		if err != nil {
			fatalf("render the manifest: %v", err)
		}
		raw = append(raw, '\n')
		if info, err := os.Lstat(opts.manifest); err == nil && (!info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0) {
			fatalf("manifest path must be a regular file")
		}
		file, err := os.OpenFile(opts.manifest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
		if err != nil {
			fatalf("open the manifest: %v", err)
		}
		if _, err := file.Write(raw); err != nil {
			_ = file.Close()
			fatalf("write the manifest: %v", err)
		}
		if err := file.Close(); err != nil {
			fatalf("close the manifest: %v", err)
		}
		if err := os.Chmod(opts.manifest, 0o600); err != nil {
			fatalf("secure the manifest: %v", err)
		}
	}

	summary, _ := json.Marshal(seed)
	fmt.Printf("perfseed: %s in %s\n", summary, time.Since(start).Round(time.Millisecond))
}

func applyPreset(opts *options, preset string) error {
	if opts == nil {
		return errors.New("perfseed: nil options")
	}
	switch preset {
	case "small":
		opts.users, opts.remoteUsers, opts.notesPerUser, opts.follows, opts.writerTokens = 100, 1000, 100, 20, 100
	case "medium":
		opts.users, opts.remoteUsers, opts.notesPerUser, opts.follows, opts.writerTokens = 1000, 10000, 100, 20, 256
	case "large":
		opts.users, opts.remoteUsers, opts.notesPerUser, opts.follows, opts.writerTokens = 10000, 50000, 100, 20, 512
	default:
		return fmt.Errorf("unknown dataset preset %q (want small, medium or large)", preset)
	}
	return nil
}

func writeSeed(ctx context.Context, pool *pgxpool.Pool, opts options, base time.Time, database string, systemAccounts int) (*manifest, error) {
	ids, remoteIDs := accountIDs(opts, base)
	following, followers, outgoing, edges := buildFollowGraph(opts)
	fileID := ""
	if opts.storageDir != "" {
		fileID = aidxAt(base, "file", 1)
	}
	notes, visibility := buildNotes(opts, base, ids, fileID)

	reactionEvery := 2
	reactions := opts.users * opts.notesPerUser / reactionEvery

	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := createMeta(ctx, tx, base); err != nil {
		return nil, err
	}
	if err := createAccounts(ctx, tx, opts, base, ids, following); err != nil {
		return nil, err
	}
	if err := createRemoteAccounts(ctx, tx, base, remoteIDs); err != nil {
		return nil, err
	}
	if fileID != "" {
		if err := createFileFixture(ctx, tx, opts.storageDir, fileID, ids[0]); err != nil {
			return nil, err
		}
	}
	if err := createFollows(ctx, tx, base, edges, ids); err != nil {
		return nil, err
	}
	if err := createNotes(ctx, tx, opts, notes, ids); err != nil {
		return nil, err
	}
	if err := createReactions(ctx, tx, opts, notes, ids, reactionEvery); err != nil {
		return nil, err
	}
	if err := createNotifications(ctx, tx, base, opts, ids); err != nil {
		return nil, err
	}
	if err := updateCounters(ctx, tx, ids, following, followers, opts.notesPerUser); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	if _, err := pool.Exec(ctx, `ANALYZE "user", user_profile, following, note, note_reaction`); err != nil {
		return nil, fmt.Errorf("analyze: %w", err)
	}

	notificationStorage := "notification_timeline; Redis stream not seeded"
	if opts.redisAddr != "" {
		if err := seedNotificationStream(ctx, opts, ids, base); err != nil {
			return nil, err
		}
		notificationStorage = "notification_timeline and Redis stream"
		if opts.redisFanout {
			if err := seedFanoutTimelines(ctx, opts, ids, outgoing, notes); err != nil {
				return nil, err
			}
		}
	}

	minFollowers := opts.users
	maxFollowers := 0
	for _, count := range followers {
		if count < minFollowers {
			minFollowers = count
		}
		if count > maxFollowers {
			maxFollowers = count
		}
	}
	hotFollowers := followers[followHub]
	hotShare := 0.0
	if len(edges) > 0 {
		hotShare = math.Round(float64(hotFollowers)/float64(len(edges))*1e6) / 1e6
	}

	targetNote := notes[opts.notesPerUser+opts.notesPerUser-1]
	targetNotes := make([]string, opts.notesPerUser)
	for i := range targetNotes {
		targetNotes[i] = notes[opts.notesPerUser+i].id
	}
	deepNote := notes[opts.notesPerUser+opts.notesPerUser/2]
	homeCursorIndex := (opts.follows + 1) * opts.notesPerUser / 2
	if homeCursorIndex >= len(notes) {
		homeCursorIndex = len(notes) - 1
	}
	homeNote := notes[homeCursorIndex]
	datasetMidNote := notes[len(notes)/2]
	writerTokens := make([]string, opts.writerTokens)
	for i := range writerTokens {
		writerTokens[i] = tokenOf(i)
	}
	reactionAuthor := opts.users * 3 / 4
	if reactionAuthor < 2 {
		reactionAuthor = 1
	}
	reactionNotes := make([]string, 0, opts.notesPerUser*10)
	for author := reactionAuthor; author < opts.users && len(reactionNotes) < opts.notesPerUser*10; author++ {
		// The seeded reactions use every second note. An odd slot is therefore
		// free for the write benchmark and cannot turn a create into a
		// duplicate before the benchmark starts.
		for slot := 1; slot < opts.notesPerUser; slot += 2 {
			reactionNotes = append(reactionNotes, notes[author*opts.notesPerUser+slot].id)
		}
	}
	return &manifest{
		FormatVersion:       2,
		Database:            database,
		Seed:                opts.seed,
		BaseTime:            base,
		Users:               opts.users + opts.remoteUsers,
		TotalAccounts:       opts.users + opts.remoteUsers + systemAccounts,
		SystemAccounts:      systemAccounts,
		LocalUsers:          opts.users,
		RemoteUsers:         opts.remoteUsers,
		Follows:             len(edges),
		FollowsPerUser:      opts.follows,
		Notes:               len(notes),
		NotesPerUser:        opts.notesPerUser,
		Reactions:           reactions,
		Notifications:       opts.notifications,
		NotificationStorage: notificationStorage,
		FanoutTimeline:      opts.redisFanout,
		Visibility:          visibility,
		FollowerMin:         minFollowers,
		FollowerMax:         maxFollowers,
		FollowerMean:        float64(len(edges)) / float64(opts.users),
		FollowerP50:         followerQuantile(followers, 0.50),
		FollowerP90:         followerQuantile(followers, 0.90),
		FollowerP99:         followerQuantile(followers, 0.99),
		HotUserID:           ids[followHub],
		HotUsername:         usernameOf(followHub),
		HotUserFollowers:    hotFollowers,
		HotUserShare:        hotShare,
		WriterUsername:      usernameOf(0),
		WriterToken:         tokenOf(0),
		WriterTokens:        writerTokens,
		WriterUserID:        ids[0],
		TargetUsername:      usernameOf(1),
		TargetUserID:        ids[1],
		TargetNoteID:        targetNote.id,
		TargetNoteIDs:       targetNotes,
		ReactionNoteIDs:     reactionNotes,
		DeepCursorID:        deepNote.id,
		DeepCursorMs:        deepNote.at.UnixMilli(),
		HomeCursorID:        homeNote.id,
		HomeCursorMs:        homeNote.at.UnixMilli(),
		DatasetMidCursorID:  datasetMidNote.id,
		DatasetMidCursorMs:  datasetMidNote.at.UnixMilli(),
		SearchQuery:         "performance",
		Scenario:            "synthetic local and remote accounts; federation delivery disabled",
		Preset:              opts.preset,
	}, nil
}

func followerQuantile(values []int, p float64) int {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]int(nil), values...)
	sort.Ints(sorted)
	index := int(math.Ceil(p*float64(len(sorted)))) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(sorted) {
		index = len(sorted) - 1
	}
	return sorted[index]
}

func accountIDs(opts options, base time.Time) ([]string, []string) {
	ids := make([]string, opts.users)
	remoteIDs := make([]string, opts.remoteUsers)
	for i := range ids {
		ids[i] = aidxAt(base.Add(time.Duration(i)*time.Second), "usrp", uint64(i+1))
	}
	for i := range remoteIDs {
		remoteIDs[i] = aidxAt(base.Add(time.Duration(opts.users+i)*time.Second), "usrr", uint64(i+1))
	}
	return ids, remoteIDs
}

func buildFollowGraph(opts options) (following, followers []int, outgoing [][]int, edges []follow) {
	following = make([]int, opts.users)
	followers = make([]int, opts.users)
	outgoing = make([][]int, opts.users)
	edges = make([]follow, 0, opts.users*opts.follows)
	for i := 0; i < opts.users; i++ {
		var targets []int
		if i == 0 {
			targets = make([]int, opts.follows)
			for k := range targets {
				targets[k] = k + 1
			}
		} else {
			rng := mathrand.New(mathrand.NewSource(opts.seed + int64(i)*7919))
			seen := make(map[int]struct{}, opts.follows)
			targets = make([]int, 0, opts.follows)
			for len(targets) < opts.follows {
				target := rng.Intn(opts.users - 1)
				if target >= i {
					target++
				}
				if _, ok := seen[target]; ok {
					continue
				}
				seen[target] = struct{}{}
				targets = append(targets, target)
			}
			// Every account gives one follow slot to the hub account instead
			// of the last random edge, so every account keeps the configured
			// number of followees and the hub keeps a deterministic large
			// share of the follow graph at every dataset scale.
			if opts.follows > 0 && i != followHub && i%followHubEvery == 0 {
				if _, ok := seen[followHub]; !ok {
					targets[len(targets)-1] = followHub
				}
			}
		}
		following[i] = len(targets)
		outgoing[i] = targets
		for _, target := range targets {
			edges = append(edges, follow{follower: i, followee: target})
			followers[target]++
		}
	}
	return following, followers, outgoing, edges
}

func buildNotes(opts options, base time.Time, ids []string, fileID string) ([]note, map[string]int) {
	notes := make([]note, 0, opts.users*opts.notesPerUser)
	visibility := make(map[string]int, 4)
	for n := 0; n < opts.users*opts.notesPerUser; n++ {
		author := n / opts.notesPerUser
		slot := n % opts.notesPerUser
		at := base.Add(time.Duration(n) * 10 * time.Second)
		kind := "public"
		switch slot % 100 {
		case 96:
			kind = "home"
		case 97, 98:
			kind = "followers"
		case 99:
			kind = "specified"
		}
		files, visible := []string{}, []string{}
		if fileID != "" && slot%10 == 0 {
			files = []string{fileID}
		}
		if kind == "specified" {
			visible = []string{ids[(author+1)%opts.users]}
		}
		notes = append(notes, note{
			id: aidxAt(at, "note", uint64(n+1)), author: author, visibility: kind,
			at: at, files: files, visible: visible,
		})
		visibility[kind]++
	}
	return notes, visibility
}

func createMeta(ctx context.Context, tx pgx.Tx, base time.Time) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO meta (id, name, description, "disableRegistration", "ugcVisibilityForVisitor", policies)
		VALUES ($1, $2, $3, false, 'all', '{"canSearchNotes": true}'::jsonb)
	`, aidxAt(base, "meta", 1), "Performance Baseline", "Synthetic local data for backend performance measurements")
	if err != nil {
		return fmt.Errorf("insert meta: %w", err)
	}
	return nil
}

func createAccounts(ctx context.Context, tx pgx.Tx, opts options, base time.Time, ids []string, following []int) error {
	privateKey, publicKey, err := benchmarkKeypair()
	if err != nil {
		return err
	}
	now := base

	if err := copyBatched(ctx, tx, "user",
		[]string{"id", "updatedAt", "username", "usernameLower", "name", "followersCount", "followingCount", "notesCount", "token", "isExplorable", "lastActiveDate", "avatarDecorations"},
		opts.users,
		func(i int) []any {
			return []any{
				ids[i],
				now.Add(-time.Duration(opts.users-i) * time.Second),
				usernameOf(i),
				usernameOf(i),
				fmt.Sprintf("Performance User %05d", i),
				0,
				following[i],
				opts.notesPerUser,
				tokenOf(i),
				true,
				now,
				"[]",
			}
		}); err != nil {
		return fmt.Errorf("copy users: %w", err)
	}

	if err := copyBatched(ctx, tx, "user_profile",
		[]string{"userId"},
		opts.users,
		func(i int) []any { return []any{ids[i]} }); err != nil {
		return fmt.Errorf("copy user profiles: %w", err)
	}

	if err := copyBatched(ctx, tx, "user_keypair",
		[]string{"userId", "publicKey", "privateKey"},
		opts.users,
		func(i int) []any { return []any{ids[i], publicKey, privateKey} }); err != nil {
		return fmt.Errorf("copy user keypairs: %w", err)
	}

	if err := copyBatched(ctx, tx, "used_username",
		[]string{"username", "createdAt"},
		opts.users,
		func(i int) []any { return []any{usernameOf(i), now.Add(-time.Duration(opts.users-i) * time.Second)} }); err != nil {
		return fmt.Errorf("copy used usernames: %w", err)
	}

	return nil
}

func createRemoteAccounts(ctx context.Context, tx pgx.Tx, base time.Time, ids []string) error {
	const host = "remote.test"
	if err := copyBatched(ctx, tx, "user",
		[]string{"id", "updatedAt", "username", "usernameLower", "name", "host", "inbox", "sharedInbox", "uri", "followersUri", "lastFetchedAt", "isExplorable"},
		len(ids), func(i int) []any {
			name := fmt.Sprintf("remote%06d", i)
			actor := fmt.Sprintf("https://%s/users/%s", host, name)
			return []any{ids[i], base, name, name, fmt.Sprintf("Synthetic Remote %06d", i), host,
				actor + "/inbox", "https://" + host + "/inbox", actor, actor + "/followers", base, true}
		}); err != nil {
		return fmt.Errorf("copy remote users: %w", err)
	}
	if err := copyBatched(ctx, tx, "user_profile", []string{"userId", "userHost"}, len(ids),
		func(i int) []any { return []any{ids[i], host} }); err != nil {
		return fmt.Errorf("copy remote profiles: %w", err)
	}
	return nil
}

func createFileFixture(ctx context.Context, tx pgx.Tx, folder, fileID, ownerID string) error {
	const body = "Synthetic Miuno DevLab attachment\n"
	const key = "devlab-fixture.txt"
	store := storage.NewLocal(folder, "")
	if err := store.Put(ctx, key, bytes.NewReader([]byte(body)), storage.Options{ContentType: "text/plain"}); err != nil {
		return fmt.Errorf("write local file fixture: %w", err)
	}
	sum := md5.Sum([]byte(body))
	url := store.URL(key)
	if err := copyBatched(ctx, tx, "drive_file",
		[]string{"id", "userId", "md5", "name", "type", "size", "properties", "storedInternal", "url", "accessKey"}, 1,
		func(int) []any {
			return []any{fileID, ownerID, fmt.Sprintf("%x", sum), key, "text/plain", len(body), "{}", true, url, key}
		}); err != nil {
		return fmt.Errorf("insert local file fixture: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO drive_storage (file_id, backend_id, backend_kind, object_keys, public_urls, state)
		VALUES ($1, $2, 'local', ARRAY[$3]::text[], ARRAY[$4]::text[], 'ready')
	`, fileID, store.ID(), key, url); err != nil {
		return fmt.Errorf("record local file fixture: %w", err)
	}
	return nil
}

func fileTypes(fileIDs []string) []string {
	if len(fileIDs) == 0 {
		return []string{}
	}
	return []string{"text/plain"}
}

func createFollows(ctx context.Context, tx pgx.Tx, base time.Time, edges []follow, ids []string) error {
	return copyBatched(ctx, tx, "following",
		[]string{"id", "followeeId", "followerId", "withReplies"},
		len(edges),
		func(i int) []any {
			return []any{
				aidxAt(base.Add(time.Duration(i)*time.Millisecond), "folw", uint64(i+1)),
				ids[edges[i].followee],
				ids[edges[i].follower],
				false,
			}
		})
}

func createNotes(ctx context.Context, tx pgx.Tx, opts options, notes []note, ids []string) error {
	return copyBatched(ctx, tx, "note",
		[]string{"id", "text", "userId", "visibility", "localOnly", "fileIds", "attachedFileTypes", "visibleUserIds"},
		len(notes),
		func(i int) []any {
			n := notes[i]
			return []any{
				n.id,
				fmt.Sprintf("synthetic performance note %06d seed=%d", i, opts.seed),
				ids[n.author],
				n.visibility,
				false,
				n.files,
				fileTypes(n.files),
				n.visible,
			}
		})
}

func createReactions(ctx context.Context, tx pgx.Tx, opts options, notes []note, ids []string, every int) error {
	count := len(notes) / every
	if err := copyBatched(ctx, tx, "note_reaction",
		[]string{"id", "userId", "noteId", "reaction"},
		count,
		func(i int) []any {
			n := notes[i*every]
			reactor := (i*13 + 7) % opts.users
			if reactor == n.author {
				reactor = (reactor + 1) % opts.users
			}
			return []any{
				aidxAt(n.at.Add(time.Second), "reac", uint64(i+1)),
				ids[reactor],
				n.id,
				"👍",
			}
		}); err != nil {
		return fmt.Errorf("copy reactions: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE note AS n
		SET reactions = '{"👍": 1}'::jsonb,
		    "reactionAndUserPairCache" = ARRAY[r."userId" || '/👍']
		FROM note_reaction AS r
		WHERE r."noteId" = n.id
	`); err != nil {
		return fmt.Errorf("update reaction caches: %w", err)
	}
	return nil
}

func createNotifications(ctx context.Context, tx pgx.Tx, base time.Time, opts options, ids []string) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass('public.notification_timeline') IS NOT NULL`).Scan(&exists); err != nil {
		return fmt.Errorf("inspect notification_timeline: %w", err)
	}
	if !exists || opts.notifications == 0 {
		return nil
	}

	type notification struct {
		ID         string    `json:"id"`
		CreatedAt  time.Time `json:"createdAt"`
		Type       string    `json:"type"`
		NotifierID string    `json:"notifierId"`
	}

	now := base
	return copyBatched(ctx, tx, "notification_timeline",
		[]string{"id", "userId", "data"},
		opts.notifications,
		func(i int) []any {
			at := now.Add(-time.Duration(opts.notifications-i) * time.Minute)
			n := notification{
				ID:         aidxAt(at, "notf", uint64(i+1)),
				CreatedAt:  at,
				Type:       "follow",
				NotifierID: ids[1],
			}
			raw, _ := json.Marshal(n)
			return []any{n.ID, ids[0], raw}
		})
}

func updateCounters(ctx context.Context, tx pgx.Tx, ids []string, following, followers []int, notesPerUser int) error {
	if _, err := tx.Exec(ctx, `
		CREATE TEMP TABLE perfseed_counts (
			"userId" character varying(32) PRIMARY KEY,
			followers integer NOT NULL,
			following integer NOT NULL,
			notes integer NOT NULL
		) ON COMMIT DROP
	`); err != nil {
		return fmt.Errorf("create the counter table: %w", err)
	}
	if err := copyBatched(ctx, tx, "perfseed_counts",
		[]string{"userId", "followers", "following", "notes"},
		len(ids),
		func(i int) []any { return []any{ids[i], followers[i], following[i], notesPerUser} }); err != nil {
		return fmt.Errorf("copy the counters: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE "user" AS u
		SET "followersCount" = c.followers,
		    "followingCount" = c.following,
		    "notesCount" = c.notes
		FROM perfseed_counts AS c
		WHERE c."userId" = u.id
	`); err != nil {
		return fmt.Errorf("update the counters: %w", err)
	}
	return nil
}

func seedNotificationStream(ctx context.Context, opts options, ids []string, base time.Time) error {
	client := redis.NewClient(&redis.Options{Addr: opts.redisAddr, DB: opts.redisDB})
	defer client.Close()
	if err := client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("connect Redis: %w", err)
	}

	key := "notificationTimeline:" + ids[0]
	for i := 0; i < opts.notifications; i++ {
		at := base.Add(-time.Duration(opts.notifications-i) * time.Minute)
		id := aidxAt(at, "notf", uint64(i+1))
		streamID, err := streamIDOfAIDX(id)
		if err != nil {
			return err
		}
		body := map[string]any{
			"id":         id,
			"createdAt":  at.Format(time.RFC3339Nano),
			"type":       "follow",
			"notifierId": ids[1],
		}
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("render notification: %w", err)
		}
		if err := client.XAdd(ctx, &redis.XAddArgs{
			Stream: key,
			ID:     streamID,
			Values: []any{"data", raw},
		}).Err(); err != nil {
			return fmt.Errorf("append notification stream: %w", err)
		}
	}
	return nil
}

// fanoutMaxLen is the default length of a fanout timeline.
//
// The upstream Meta row sets perUserHomeTimelineCacheMax and
// perLocalUserUserTimelineCacheMax to 300. The seed uses that value for the
// three timelines a read benchmark asks for.
const fanoutMaxLen = 300

// seedFanoutTimelines mirrors the timelines the upstream FanoutTimelineService
// would build from the synthetic notes.
//
// The seed does not send a note through Misskey's create path, so the fanout
// timeline keys are otherwise empty and every benchmark read would fall back
// to PostgreSQL. These lists make the documented Misskey FTT path measurable
// with the same rows the database-only comparison uses.
func seedFanoutTimelines(ctx context.Context, opts options, ids []string, outgoing [][]int, notes []note) error {
	client := redis.NewClient(&redis.Options{Addr: opts.redisAddr, DB: opts.redisDB})
	defer client.Close()
	if err := client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("connect Redis for fanout timelines: %w", err)
	}

	byAuthor := make([][]string, opts.users)
	local := make([]string, 0, len(notes))
	for _, n := range notes {
		byAuthor[n.author] = append(byAuthor[n.author], n.id)
		if n.visibility == "public" {
			local = append(local, n.id)
		}
	}
	sortDescending(local)
	if len(local) > fanoutMaxLen {
		local = local[:fanoutMaxLen]
	}
	if err := client.RPush(ctx, "list:localTimeline", stringSliceToAny(local)...).Err(); err != nil {
		return fmt.Errorf("seed local timeline: %w", err)
	}

	pipeline := client.Pipeline()
	pending := 0
	flush := func() error {
		if pending == 0 {
			return nil
		}
		if _, err := pipeline.Exec(ctx); err != nil {
			return err
		}
		pending = 0
		return nil
	}

	for userID, author := range ids {
		userNotes := append([]string(nil), byAuthor[userID]...)
		for _, followee := range outgoing[userID] {
			userNotes = append(userNotes, byAuthor[followee]...)
		}
		sortDescending(userNotes)
		if len(userNotes) > fanoutMaxLen {
			userNotes = userNotes[:fanoutMaxLen]
		}

		home := append([]string(nil), userNotes...)
		own := append([]string(nil), byAuthor[userID]...)
		sortDescending(own)
		if len(own) > fanoutMaxLen {
			own = own[:fanoutMaxLen]
		}

		pipeline.RPush(ctx, "list:userTimeline:"+author, stringSliceToAny(own)...)
		pipeline.RPush(ctx, "list:homeTimeline:"+author, stringSliceToAny(home)...)
		pending += 2
		if pending >= 200 {
			if err := flush(); err != nil {
				return fmt.Errorf("seed fanout timelines: %w", err)
			}
		}
	}
	if err := flush(); err != nil {
		return fmt.Errorf("seed fanout timelines: %w", err)
	}
	return nil
}

func sortDescending(ids []string) {
	sort.Sort(sort.Reverse(sort.StringSlice(ids)))
}

func stringSliceToAny(values []string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}

func copyBatched(ctx context.Context, tx pgx.Tx, table string, columns []string, total int, row func(int) []any) error {
	identifier := pgx.Identifier{table}
	rows := make([][]any, 0, batchSize)
	for i := 0; i < total; i++ {
		rows = append(rows, row(i))
		if len(rows) == batchSize {
			if _, err := tx.CopyFrom(ctx, identifier, columns, pgx.CopyFromRows(rows)); err != nil {
				return err
			}
			rows = rows[:0]
		}
	}
	if len(rows) > 0 {
		if _, err := tx.CopyFrom(ctx, identifier, columns, pgx.CopyFromRows(rows)); err != nil {
			return err
		}
	}
	return nil
}

func benchmarkKeypair() (string, string, error) {
	rng := mathrand.New(mathrand.NewSource(20261129))
	key, err := rsa.GenerateKey(rng, 2048)
	if err != nil {
		return "", "", fmt.Errorf("generate a benchmark key: %w", err)
	}
	privateDER := x509.MarshalPKCS1PrivateKey(key)
	privatePEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: privateDER})
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return "", "", fmt.Errorf("render the public benchmark key: %w", err)
	}
	publicPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER})
	return string(privatePEM), string(publicPEM), nil
}

func streamIDOfAIDX(id string) (string, error) {
	if len(id) != 16 {
		return "", errors.New("perfseed: malformed AIDX")
	}
	ms, ok := new(big.Int).SetString(id[:8], 36)
	if !ok {
		return "", errors.New("perfseed: malformed AIDX time")
	}
	ms.Add(ms, big.NewInt(aidxEpoch))
	additional, ok := new(big.Int).SetString(id[8:], 36)
	if !ok {
		return "", errors.New("perfseed: malformed AIDX suffix")
	}
	return strconv.FormatInt(ms.Int64(), 10) + "-" + additional.String(), nil
}

func aidxAt(at time.Time, node string, counter uint64) string {
	ms := at.UnixMilli() - aidxEpoch
	if ms < 0 {
		ms = 0
	}
	timePart := strconv.FormatUint(uint64(ms), 36)
	if len(timePart) > 8 {
		timePart = timePart[len(timePart)-8:]
	}
	timePart = strings.Repeat("0", 8-len(timePart)) + timePart

	if len(node) != 4 {
		node = aidxNode
	}
	suffix := strconv.FormatUint(counter, 36)
	if len(suffix) > 4 {
		suffix = suffix[len(suffix)-4:]
	}
	suffix = strings.Repeat("0", 4-len(suffix)) + suffix
	return timePart + node + suffix
}

func usernameOf(index int) string {
	return fmt.Sprintf("perf%05d", index)
}

func tokenOf(index int) string {
	return fmt.Sprintf("p%015x", index)
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "perfseed: "+format+"\n", args...)
	os.Exit(1)
}
