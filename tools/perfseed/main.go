/*
 * SPDX-FileCopyrightText: misskey-go contributors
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
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"math/big"
	mathrand "math/rand"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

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
)

// options holds the command line of the seed.
type options struct {
	dsn           string
	users         int
	notesPerUser  int
	follows       int
	seed          int64
	baseTime      string
	notifications int
	writerTokens  int
	redisAddr     string
	redisDB       int
	redisFanout   bool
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
}

// manifest is the machine-readable description of what the seed wrote.
type manifest struct {
	FormatVersion       int            `json:"formatVersion"`
	GeneratedAt         time.Time      `json:"generatedAt"`
	Database            string         `json:"database"`
	Seed                int64          `json:"seed"`
	BaseTime            time.Time      `json:"baseTime"`
	Users               int            `json:"users"`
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
	WriterUsername      string         `json:"writerUsername"`
	WriterToken         string         `json:"writerToken"`
	WriterTokens        []string       `json:"writerTokens"`
	WriterUserID        string         `json:"writerUserId"`
	TargetUsername      string         `json:"targetUsername"`
	TargetUserID        string         `json:"targetUserId"`
	TargetNoteID        string         `json:"targetNoteId"`
	TargetNoteIDs       []string       `json:"targetNoteIds"`
	ReactionNoteIDs     []string       `json:"reactionNoteIds"`
	Scenario            string         `json:"scenario"`
}

func main() {
	opts := options{}
	flag.StringVar(&opts.dsn, "dsn", "", "PostgreSQL DSN of an empty benchmark database")
	flag.IntVar(&opts.users, "users", 1000, "number of local accounts")
	flag.IntVar(&opts.notesPerUser, "notes-per-user", 20, "notes written by each account")
	flag.IntVar(&opts.follows, "follows-per-user", 50, "accounts followed by each account")
	flag.Int64Var(&opts.seed, "seed", 20261129, "PRNG seed of the follow graph")
	flag.StringVar(&opts.baseTime, "base-time", "", "RFC3339 base time; empty means seven days before now")
	flag.IntVar(&opts.notifications, "notifications", 20, "notifications written for the writer account")
	flag.IntVar(&opts.writerTokens, "writer-tokens", 256, "number of accounts whose tokens are put in the write pool")
	flag.StringVar(&opts.redisAddr, "redis", "", "Redis address for a Misskey notification stream; empty skips it")
	flag.IntVar(&opts.redisDB, "redis-db", 0, "Redis database for the Misskey notification stream")
	flag.BoolVar(&opts.redisFanout, "redis-fanout", false, "seed the Misskey home, local and user fanout timelines")
	flag.StringVar(&opts.manifest, "manifest", "", "path of the JSON manifest to write")
	flag.Parse()

	if opts.dsn == "" {
		fatalf("-dsn is required")
	}
	if opts.users < 2 {
		fatalf("-users must be at least 2")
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

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	base := time.Now().UTC().Add(-7 * 24 * time.Hour).Truncate(time.Hour)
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

	var users int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM "user"`).Scan(&users); err != nil {
		fatalf("count the users: %v", err)
	}
	if users != 0 {
		fatalf("the database already holds %d accounts; seed an empty database", users)
	}

	var database string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&database); err != nil {
		fatalf("read the database name: %v", err)
	}

	start := time.Now()
	seed, err := writeSeed(ctx, pool, opts, base, database)
	if err != nil {
		fatalf("%v", err)
	}
	seed.GeneratedAt = time.Now().UTC()

	if opts.manifest != "" {
		raw, err := json.MarshalIndent(seed, "", "  ")
		if err != nil {
			fatalf("render the manifest: %v", err)
		}
		raw = append(raw, '\n')
		if err := os.WriteFile(opts.manifest, raw, 0o644); err != nil {
			fatalf("write the manifest: %v", err)
		}
	}

	summary, _ := json.Marshal(seed)
	fmt.Printf("perfseed: %s in %s\n", summary, time.Since(start).Round(time.Millisecond))
}

func writeSeed(ctx context.Context, pool *pgxpool.Pool, opts options, base time.Time, database string) (*manifest, error) {
	ids := make([]string, opts.users)
	for i := range ids {
		ids[i] = aidxAt(base.Add(time.Duration(i)*time.Second), "usrp", uint64(i+1))
	}

	following := make([]int, opts.users)
	followers := make([]int, opts.users)
	outgoing := make([][]int, opts.users)
	edges := make([]follow, 0, opts.users*opts.follows)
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
		}
		following[i] = len(targets)
		outgoing[i] = targets
		for _, target := range targets {
			edges = append(edges, follow{follower: i, followee: target})
			followers[target]++
		}
	}

	notes := make([]note, 0, opts.users*opts.notesPerUser)
	visibility := make(map[string]int, 3)
	for n := 0; n < opts.users*opts.notesPerUser; n++ {
		author := n / opts.notesPerUser
		slot := n % opts.notesPerUser
		at := base.Add(time.Duration(slot)*6*time.Hour + time.Duration(author)*60*time.Millisecond)
		kind := "public"
		switch slot % 20 {
		case 18:
			kind = "home"
		case 19:
			kind = "followers"
		}
		notes = append(notes, note{
			id:         aidxAt(at, "note", uint64(n+1)),
			author:     author,
			visibility: kind,
			at:         at,
		})
		visibility[kind]++
	}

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
	if err := createAccounts(ctx, tx, opts, ids, following); err != nil {
		return nil, err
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
		if err := seedNotificationStream(ctx, opts, ids); err != nil {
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

	targetNote := notes[opts.notesPerUser+opts.notesPerUser-1]
	targetNotes := make([]string, opts.notesPerUser)
	for i := range targetNotes {
		targetNotes[i] = notes[opts.notesPerUser+i].id
	}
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
		FormatVersion:       1,
		Database:            database,
		Seed:                opts.seed,
		BaseTime:            base,
		Users:               opts.users,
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
		WriterUsername:      usernameOf(0),
		WriterToken:         tokenOf(0),
		WriterTokens:        writerTokens,
		WriterUserID:        ids[0],
		TargetUsername:      usernameOf(1),
		TargetUserID:        ids[1],
		TargetNoteID:        targetNote.id,
		TargetNoteIDs:       targetNotes,
		ReactionNoteIDs:     reactionNotes,
		Scenario:            "local-only; federation disabled; no remote accounts or delivery",
	}, nil
}

func createMeta(ctx context.Context, tx pgx.Tx, base time.Time) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO meta (id, name, description, "disableRegistration", "ugcVisibilityForVisitor")
		VALUES ($1, $2, $3, false, 'all')
	`, aidxAt(base, "meta", 1), "Performance Baseline", "Synthetic local data for backend performance measurements")
	if err != nil {
		return fmt.Errorf("insert meta: %w", err)
	}
	return nil
}

func createAccounts(ctx context.Context, tx pgx.Tx, opts options, ids []string, following []int) error {
	privateKey, publicKey, err := benchmarkKeypair()
	if err != nil {
		return err
	}
	now := time.Now().UTC()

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
		[]string{"id", "text", "userId", "visibility", "localOnly"},
		len(notes),
		func(i int) []any {
			n := notes[i]
			return []any{
				n.id,
				fmt.Sprintf("synthetic performance note %06d seed=%d", i, opts.seed),
				ids[n.author],
				n.visibility,
				false,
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

	now := time.Now().UTC()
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

func seedNotificationStream(ctx context.Context, opts options, ids []string) error {
	client := redis.NewClient(&redis.Options{Addr: opts.redisAddr, DB: opts.redisDB})
	defer client.Close()
	if err := client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("connect Redis: %w", err)
	}

	key := "notificationTimeline:" + ids[0]
	for i := 0; i < opts.notifications; i++ {
		at := time.Now().UTC().Add(-time.Duration(opts.notifications-i) * time.Minute)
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
	key, err := rsa.GenerateKey(rand.Reader, 2048)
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
