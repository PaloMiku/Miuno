/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Command seedgen writes the seed of the rehearsal of the migration of a fork.
//
// The seed is the shape of a small instance: five accounts, sixteen notes,
// twenty-four reactions, four followings, three files, two polls, one custom
// emoji. The identifiers are minted by the port itself (internal/mid), the keys
// are the keys of the port (internal/core/keypair) and the passwords are the
// hashes of the port (internal/passwd), so that the rehearsal copies what a
// real instance holds rather than what a fixture holds.
//
// The seed is written for the schema of a database that already exists: the
// generator reads the columns of the database and writes the columns that the
// schema has. A schema of an older upstream backend asks for columns that the
// current one does not have (`createdAt` of a note, of an account and of the
// rows that carry a moment), and the generator fills them.
//
// The four forks are the same seed with the shape of the fork on top of it,
// which is what the profile of the copy has to tell apart.
//
// Usage:
//
//	go run ./tools/seedgen -dsn postgres://… -out seed.sql
package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/argon2"

	"github.com/PaloMiku/miuno/internal/core/keypair"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/passwd"
)

// The instance the seed is the shape of.
const (
	instanceHost = "src.example"
	instanceURL  = "https://src.example"
	remoteHost   = "remote.example"
)

// upstreamTipTimestamp is the timestamp of the last migration of the upstream
// backend that the port was built against. It is the same number that the
// package of the copy carries, and it is the boundary that tells a source that
// is behind the upstream from one that is not.
const upstreamTipTimestamp = 1791109435844

// account is one account of the seed.
type account struct {
	id       string
	username string
	host     string
	plain    string
}

// note is one note of the seed.
type note struct {
	id         string
	userID     string
	text       string
	visibility string
	cw         string
	tags       []string
	emojis     []string
	mentions   []string
	visible    []string
	fileIDs    []string
	replyID    string
	replyUser  string
	renoteID   string
	renoteUser string
	hasPoll    bool
	// reactions is the count of every reaction of the note, and pairs is the
	// cache of the pairs of the account and the reaction, in the order of the
	// identifiers of the rows of note_reaction.
	reactions map[string]int
	pairs     []string
}

// reaction is one row of note_reaction.
type reaction struct {
	id       string
	userID   string
	noteID   string
	reaction string
}

// col is one column of one row.
type col struct {
	name  string
	value string
}

// row is one row of the seed.
type row struct {
	table string
	cols  []col
	// createdAt is the moment of the row, for the schemas that keep one. A
	// schema that does not have the column does not get it.
	createdAt string
}

// columnInfo is what the generator knows of one column of the schema.
type columnInfo struct {
	// required tells that the column may not hold nothing and fills itself
	// when the statement does not name it.
	required bool
}

// schema is the schema the seed is written for.
type schema struct {
	tables map[string]map[string]columnInfo
}

// mint is the function that mints an identifier of the seed. The identifiers
// are minted by the port, and they are minted at fixed moments, so that the
// file that the generator writes is the same every time it is written.
var mint func(minutes int) string

func main() {
	dsn := flag.String("dsn", "", "the database whose schema the seed is written for")
	out := flag.String("out", "", "the file to write the seed into")
	argon2For := flag.String("argon2", "", "the account whose password is written as argon2id, the way the forks write it")
	lastMigration := flag.Int64("last-migration", upstreamTipTimestamp, "the timestamp of the last migration that the source applied")
	lastMigrationName := flag.String("last-migration-name", "FollowApprovalByAccountAge", "the name of the last migration that the source applied")
	flag.Parse()

	if *dsn == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "seedgen: -dsn and -out are required")
		os.Exit(2)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	target, err := introspect(ctx, *dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "seedgen: read the schema: %v\n", err)
		os.Exit(1)
	}

	base := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	at := func(minutes int) time.Time { return base.Add(time.Duration(minutes) * time.Minute) }
	mint = func(minutes int) string { return mid.AID(at(minutes)) }

	accounts := []account{
		{id: mid.AID(at(0)), username: "alice"},
		{id: mid.AID(at(1)), username: "bob"},
		{id: mid.AID(at(2)), username: "carol"},
		{id: mid.AID(at(3)), username: "dave"},
		{id: mid.AID(at(4)), username: "eve", host: remoteHost},
	}
	for i := range accounts {
		if accounts[i].host == "" {
			accounts[i].plain = accounts[i].username + "-pass"
		}
	}

	notes := []note{
		{id: mid.AID(at(10)), userID: accounts[0].id, text: "note 01 with a hashtag #miuno", visibility: "public", tags: []string{"miuno"}},
		{id: mid.AID(at(11)), userID: accounts[0].id, text: "note 02 with a mention @bob", visibility: "public", mentions: []string{"bob"}},
		{id: mid.AID(at(12)), userID: accounts[1].id, text: "note 03 behind a cw", visibility: "home", cw: "cw 03"},
		{id: mid.AID(at(13)), userID: accounts[1].id, text: "note 04 for the followers", visibility: "followers"},
		{id: mid.AID(at(14)), userID: accounts[2].id, text: "note 05 with a file", visibility: "public", fileIDs: []string{"file0000000000000000000000001"}},
		{id: mid.AID(at(15)), userID: accounts[2].id, text: "note 06 for one account", visibility: "specified", visible: []string{"bob"}},
		{id: mid.AID(at(16)), userID: accounts[3].id, text: "note 07 with a poll", visibility: "public", hasPoll: true},
		{id: mid.AID(at(17)), userID: accounts[3].id, text: "note 08 with a custom emoji", visibility: "public", emojis: []string{"miuno"}},
		{id: mid.AID(at(18)), userID: accounts[0].id, text: "note 09 answers note 05", visibility: "public"},
		{id: mid.AID(at(19)), userID: accounts[1].id, text: "note 10 renotes note 01", visibility: "public"},
		{id: mid.AID(at(20)), userID: accounts[0].id, text: "note 11", visibility: "public"},
		{id: mid.AID(at(21)), userID: accounts[2].id, text: "note 12", visibility: "public"},
		{id: mid.AID(at(22)), userID: accounts[1].id, text: "note 13 with a poll", visibility: "public", hasPoll: true},
		{id: mid.AID(at(23)), userID: accounts[3].id, text: "note 14", visibility: "public"},
		{id: mid.AID(at(24)), userID: accounts[0].id, text: "note 15", visibility: "public"},
		{id: mid.AID(at(25)), userID: accounts[2].id, text: "note 16", visibility: "public"},
	}

	// The reply and the renote point at a note of the seed. The identifiers are
	// filled in here and not in the list above, because the noise of the
	// identifier of a moment is not the same every time it is minted.
	notes[8].replyID = notes[4].id
	notes[8].replyUser = notes[4].userID
	notes[9].renoteID = notes[0].id
	notes[9].renoteUser = notes[0].userID

	// The reactions. Every one of the first twelve notes carries two of them,
	// one of them a custom emoji of the instance.
	var reactions []reaction
	reactors := accounts[:4]
	for i := 0; i < 12; i++ {
		n := &notes[i]
		// The pair of the account and the reaction is the key of the row, so
		// the two accounts of a note are two different accounts.
		var who []account
		for k := 0; k < len(reactors); k++ {
			candidate := reactors[(i+k)%len(reactors)]
			if candidate.id == n.userID {
				continue
			}
			who = append(who, candidate)
			if len(who) == 2 {
				break
			}
		}
		for j := 0; j < len(who); j++ {
			kind := "👍"
			if j == 1 {
				kind = ":miuno:"
			}
			reactions = append(reactions, reaction{
				id:       mid.AID(at(30 + i*2 + j)),
				userID:   who[j].id,
				noteID:   n.id,
				reaction: kind,
			})
		}
	}

	// The caches of the notes are made of the rows, so that the seed is
	// consistent with what the copy verifies.
	for i := range notes {
		n := &notes[i]
		counts := map[string]int{}
		var pairs []string
		for _, r := range reactions {
			if r.noteID != n.id {
				continue
			}
			counts[r.reaction]++
			pairs = append(pairs, r.userID+"/"+r.reaction)
		}
		if len(counts) > 0 {
			n.reactions = counts
			n.pairs = pairs
		}
	}

	// The keys of the accounts that are local.
	keys := map[string]keypair.KeyPair{}
	for _, a := range accounts {
		if a.host != "" {
			continue
		}
		pair, err := keypair.Generate()
		if err != nil {
			fmt.Fprintf(os.Stderr, "seedgen: the key of %s: %v\n", a.username, err)
			os.Exit(1)
		}
		keys[a.id] = *pair
	}

	// The passwords. The hash of the port is bcrypt at the cost of the port;
	// the forks write argon2id as well, and the seed of the shape of the
	// Iceshrimp-JS writes it for one of the accounts.
	passwords := map[string]string{}
	for _, a := range accounts {
		if a.plain == "" {
			continue
		}
		hash, err := passwd.Hash(a.plain)
		if err != nil {
			fmt.Fprintf(os.Stderr, "seedgen: the password of %s: %v\n", a.username, err)
			os.Exit(1)
		}
		passwords[a.id] = hash
	}

	// The forks write argon2id for the passwords that they make, and they fall
	// back to bcrypt for the old ones. The seed of the shape of the
	// Iceshrimp-JS writes one account the way the fork writes it.
	if *argon2For != "" {
		for _, a := range accounts {
			if a.username != *argon2For {
				continue
			}
			hash, err := argon2id(a.plain)
			if err != nil {
				fmt.Fprintf(os.Stderr, "seedgen: the argon2id hash: %v\n", err)
				os.Exit(1)
			}
			passwords[a.id] = hash
		}
	}

	rows := seedRows(accounts, notes, reactions, keys, passwords)
	rows = append(rows, migrationRows(*lastMigration, *lastMigrationName)...)

	body, err := target.render(rows)
	if err != nil {
		fmt.Fprintf(os.Stderr, "seedgen: %v\n", err)
		os.Exit(1)
	}

	if err := os.WriteFile(*out, []byte(body), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "seedgen: write %s: %v\n", *out, err)
		os.Exit(1)
	}

	fmt.Printf("seedgen: %d accounts, %d notes, %d reactions written into %s\n",
		len(accounts), len(notes), len(reactions), *out)
}

// introspect reads the columns of the tables of a schema.
func introspect(ctx context.Context, dsn string) (*schema, error) {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	defer conn.Close(ctx)

	rows, err := conn.Query(ctx, `
		SELECT table_name, column_name, is_nullable, column_default
		FROM information_schema.columns
		WHERE table_schema = 'public'`)
	if err != nil {
		return nil, fmt.Errorf("read the columns: %w", err)
	}
	defer rows.Close()

	out := &schema{tables: map[string]map[string]columnInfo{}}

	// The bookkeeping of the migrations of the instance is not one of the
	// tables of the schema: the upstream backend makes it when it starts. The
	// seed makes it too, so the rows of it are written.
	out.tables["migrations"] = map[string]columnInfo{
		"id":        {},
		"name":      {},
		"timestamp": {},
	}
	for rows.Next() {
		var table, name, nullable string
		var def *string
		if err := rows.Scan(&table, &name, &nullable, &def); err != nil {
			return nil, err
		}
		if out.tables[table] == nil {
			out.tables[table] = map[string]columnInfo{}
		}
		out.tables[table][name] = columnInfo{
			required: nullable == "NO" && def == nil,
		}
	}
	return out, rows.Err()
}

// render writes the rows into a file of SQL.
func (s *schema) render(rows []row) (string, error) {
	out := &strings.Builder{}
	out.WriteString(`-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The seed of the instance of the rehearsal.
--
-- The file is written by the generator of the seed of the rehearsal
-- (tools/seedgen) for the schema of a database that already exists,
-- and it is applied to that schema. It is the shape of a small instance, not
-- the shape of a real one: the rehearsal proves what the copy does with a
-- schema, not how long it takes on a real instance.

BEGIN;

-- The bookkeeping of the migrations of the instance. The upstream backend
-- writes it with TypeORM, and the table is not one of the tables of the
-- schema: the backend makes it when it starts.
CREATE TABLE IF NOT EXISTS migrations (
    id serial NOT NULL,
    name character varying(255) NOT NULL,
    "timestamp" bigint NOT NULL,
    CONSTRAINT migrations_pkey PRIMARY KEY (id)
);
`)

	for _, r := range rows {
		statement, err := s.statement(r)
		if err != nil {
			return "", err
		}
		if statement == "" {
			continue
		}
		out.WriteString("\n")
		out.WriteString(statement)
	}

	out.WriteString("\nCOMMIT;\n")
	return out.String(), nil
}

// statement writes the statement of one row, for the schema that is there.
//
// A row whose table the schema does not hold is left behind: an old upstream
// backend does not have every table of the current one.
func (s *schema) statement(r row) (string, error) {
	columns, ok := s.tables[r.table]
	if !ok {
		return "", nil
	}

	kept := make([]col, 0, len(r.cols))
	covered := map[string]bool{}
	for _, c := range r.cols {
		if _, ok := columns[c.name]; !ok {
			continue
		}
		kept = append(kept, c)
		covered[c.name] = true
	}
	// The schemas of the older upstream backends keep the moment of a row in a
	// column of their own, and the column is not one that fills itself.
	if _, ok := columns["createdAt"]; ok && r.createdAt != "" && !covered["createdAt"] {
		kept = append(kept, col{name: "createdAt", value: q(r.createdAt)})
		covered["createdAt"] = true
	}

	missing := make([]string, 0)
	for name, info := range columns {
		if info.required && !covered[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return "", fmt.Errorf("the table %s requires the columns %s, which the seed does not fill",
			r.table, strings.Join(missing, ", "))
	}
	if len(kept) == 0 {
		return "", nil
	}

	names := make([]string, 0, len(kept))
	values := make([]string, 0, len(kept))
	for _, c := range kept {
		names = append(names, quote(c.name))
		values = append(values, c.value)
	}
	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s);\n",
		quote(r.table), strings.Join(names, ", "), strings.Join(values, ", ")), nil
}

// seedRows builds the rows of the instance.
func seedRows(accounts []account, notes []note, reactions []reaction,
	keys map[string]keypair.KeyPair, passwords map[string]string) []row {
	rows := []row{}
	alice, bob, carol := accounts[0], accounts[1], accounts[2]

	for _, a := range accounts {
		uri := fmt.Sprintf("%s/users/%s", instanceURL, a.id)
		inbox := fmt.Sprintf("%s/users/%s/inbox", instanceURL, a.id)
		followers := fmt.Sprintf("%s/users/%s/followers", instanceURL, a.id)
		token := "NULL"
		if a.host != "" {
			uri = fmt.Sprintf("https://%s/users/%s", a.host, a.id)
			inbox = fmt.Sprintf("https://%s/users/%s/inbox", a.host, a.id)
			followers = fmt.Sprintf("https://%s/users/%s/followers", a.host, a.id)
		} else {
			token = q(fmt.Sprintf("%-16s", a.username+"-token-0001"))
		}
		rows = append(rows, row{
			table:     "user",
			createdAt: "2026-03-01T12:00:00Z",
			cols: []col{
				{"id", q(a.id)},
				{"updatedAt", q("2026-03-01T12:00:00Z")},
				{"username", q(a.username)},
				{"usernameLower", q(strings.ToLower(a.username))},
				{"name", q(a.username)},
				{"followersCount", "2"},
				{"followingCount", "2"},
				{"notesCount", "3"},
				{"host", "NULL"},
				{"inbox", q(inbox)},
				{"sharedInbox", q(inbox)},
				{"uri", q(uri)},
				{"token", token},
				{"followersUri", q(followers)},
				{"isSuspended", "false"},
				{"isLocked", "false"},
				{"isBot", "false"},
				{"isCat", "false"},
				{"isExplorable", "true"},
				{"isDeleted", "false"},
			},
		})
	}

	for _, a := range accounts {
		if a.plain == "" {
			continue
		}
		rows = append(rows, row{
			table: "user_profile",
			cols: []col{
				{"userId", q(a.id)},
				{"location", q("")},
				{"birthday", q("2000-01-01")},
				{"description", q("the profile of " + a.username)},
				{"url", q("")},
				{"email", q(a.username + "@src.example")},
				{"emailVerifyCode", q("")},
				{"twoFactorTempSecret", q("")},
				{"twoFactorSecret", q("")},
				{"password", q(passwords[a.id])},
				{"userHost", q("")},
				{"pinnedPageId", "NULL"},
				{"emailVerified", "true"},
			},
		})
	}

	for _, a := range accounts {
		pair, ok := keys[a.id]
		if !ok {
			continue
		}
		rows = append(rows, row{
			table: "user_keypair",
			cols: []col{
				{"userId", q(a.id)},
				{"publicKey", q(pair.PublicKeyPEM)},
				{"privateKey", q(pair.PrivateKeyPEM)},
			},
		})
	}

	for _, n := range notes {
		uri := fmt.Sprintf("%s/notes/%s", instanceURL, n.id)
		reactions := q("{}")
		pairs := q("{}")
		if n.reactions != nil {
			reactions = q(jsonCounts(n.reactions))
			pairs = arrayOf(n.pairs)
		}
		rows = append(rows, row{
			table:     "note",
			createdAt: "2026-03-01T12:10:00Z",
			cols: []col{
				{"id", q(n.id)},
				{"userId", q(n.userID)},
				{"text", q(n.text)},
				{"cw", q(n.cw)},
				{"visibility", q(n.visibility)},
				{"tags", arrayOf(n.tags)},
				{"emojis", arrayOf(n.emojis)},
				{"mentions", arrayOf(n.mentions)},
				{"visibleUserIds", arrayOf(n.visible)},
				{"fileIds", arrayOf(n.fileIDs)},
				{"replyId", nullable(n.replyID)},
				{"replyUserId", nullable(n.replyUser)},
				{"renoteId", nullable(n.renoteID)},
				{"renoteUserId", nullable(n.renoteUser)},
				{"hasPoll", fmt.Sprintf("%t", n.hasPoll)},
				{"localOnly", "true"},
				{"uri", q(uri)},
				{"url", q(uri)},
				{"reactions", reactions + "::jsonb"},
				{"reactionAndUserPairCache", pairs + "::character varying[]"},
				{"renoteCount", "0"},
				{"repliesCount", "0"},
				{"clippedCount", "0"},
			},
		})
	}

	for _, r := range reactions {
		rows = append(rows, row{
			table:     "note_reaction",
			createdAt: "2026-03-01T12:30:00Z",
			cols: []col{
				{"id", q(r.id)},
				{"userId", q(r.userID)},
				{"noteId", q(r.noteID)},
				{"reaction", q(r.reaction)},
			},
		})
	}

	followings := [][2]string{
		{alice.id, bob.id},
		{bob.id, alice.id},
		{carol.id, alice.id},
		{accounts[3].id, bob.id},
	}
	for i, f := range followings {
		rows = append(rows, row{
			table:     "following",
			createdAt: "2026-03-01T12:40:00Z",
			cols: []col{
				{"id", q(mint(50 + i))},
				{"followeeId", q(f[0])},
				{"followerId", q(f[1])},
				{"followerHost", q(instanceHost)},
				{"followerInbox", q(fmt.Sprintf("%s/users/%s/inbox", instanceURL, f[1]))},
				{"followerSharedInbox", q(fmt.Sprintf("%s/users/%s/inbox", instanceURL, f[1]))},
				{"followeeHost", q(instanceHost)},
				{"followeeInbox", q(fmt.Sprintf("%s/users/%s/inbox", instanceURL, f[0]))},
				{"followeeSharedInbox", q(fmt.Sprintf("%s/users/%s/inbox", instanceURL, f[0]))},
				{"notify", q("none")},
			},
		})
	}

	owners := []account{alice, bob, carol}
	for i, owner := range owners {
		id := fmt.Sprintf("file%022d", i+1)
		rows = append(rows, row{
			table:     "drive_file",
			createdAt: "2026-03-01T12:45:00Z",
			cols: []col{
				{"id", q(id)},
				{"userId", q(owner.id)},
				{"userHost", q(instanceHost)},
				{"md5", q(fmt.Sprintf("%032x", i+1))},
				{"name", q(fmt.Sprintf("%s.png", owner.username))},
				{"type", q("image/png")},
				{"size", "184320"},
				{"comment", q("")},
				{"storedInternal", "false"},
				{"url", q(fmt.Sprintf("/files/%s", id))},
				{"thumbnailUrl", q(fmt.Sprintf("/files/%s/thumbnail", id))},
				{"webpublicUrl", q(fmt.Sprintf("/files/%s/webpublic", id))},
				{"accessKey", q(id + "access")},
				{"thumbnailAccessKey", q(id + "thumb")},
				{"webpublicAccessKey", q(id + "web")},
				{"uri", q(fmt.Sprintf("%s/files/%s", instanceURL, id))},
				{"src", q(fmt.Sprintf("/files/%s", id))},
				{"folderId", "NULL"},
				{"blurhash", q("LEHV6nWB2yk8ma2NcR9M6Q8C9")},
				{"webpublicType", q("image/png")},
				{"requestIp", q("127.0.0.1")},
			},
		})
	}

	polls := []struct {
		note       note
		choices    []string
		votes      []int
		multiple   bool
		visibility string
	}{
		{note: notes[6], choices: []string{"a", "b", "c"}, votes: []int{1, 0, 0}, multiple: false, visibility: "public"},
		{note: notes[12], choices: []string{"x", "y"}, votes: []int{1, 1}, multiple: true, visibility: "public"},
	}
	for _, p := range polls {
		rows = append(rows, row{
			table: "poll",
			cols: []col{
				{"noteId", q(p.note.id)},
				{"expiresAt", q("2026-03-08T12:00:00Z")},
				{"multiple", fmt.Sprintf("%t", p.multiple)},
				{"choices", arrayOf(p.choices)},
				{"votes", intArrayOf(p.votes)},
				{"noteVisibility", q(p.visibility)},
				{"userId", q(p.note.userID)},
				{"userHost", q(instanceHost)},
				{"channelId", "NULL"},
			},
		})
	}

	votes := []struct {
		note   string
		user   string
		choice int
	}{
		{notes[6].id, alice.id, 0},
		{notes[6].id, bob.id, 0},
		{notes[6].id, carol.id, 1},
		{notes[12].id, alice.id, 0},
		{notes[12].id, accounts[3].id, 1},
		{notes[12].id, bob.id, 0},
	}
	for i, v := range votes {
		rows = append(rows, row{
			table:     "poll_vote",
			createdAt: "2026-03-01T12:50:00Z",
			cols: []col{
				{"id", q(mint(60 + i))},
				{"userId", q(v.user)},
				{"noteId", q(v.note)},
				{"choice", fmt.Sprintf("%d", v.choice)},
			},
		})
	}

	rows = append(rows, row{
		table:     "emoji",
		createdAt: "2026-03-01T12:00:00Z",
		cols: []col{
			{"id", q("emoji00000000000000000000001")},
			{"updatedAt", q("2026-03-01T12:00:00Z")},
			{"name", q("miuno")},
			{"host", q(instanceHost)},
			{"originalUrl", q(fmt.Sprintf("%s/emoji/miuno.png", instanceURL))},
			{"uri", q(fmt.Sprintf("%s/emoji/miuno.png", instanceURL))},
			{"type", q("unicode")},
			{"category", q("custom")},
			{"publicUrl", q(fmt.Sprintf("%s/emoji/miuno.png", instanceURL))},
			{"license", q("CC BY 4.0")},
		},
	})

	rows = append(rows, row{
		table:     "app",
		createdAt: "2026-03-01T12:00:00Z",
		cols: []col{
			{"id", q("app000000000000000000000001")},
			{"userId", q(alice.id)},
			{"secret", q("the-secret-of-the-application")},
			{"name", q("the application of the rehearsal")},
			{"description", q("")},
			{"permission", "'{read}'::character varying[]"},
			{"callbackUrl", q("")},
		},
	})

	for i, owner := range owners {
		rows = append(rows, row{
			table:     "access_token",
			createdAt: "2026-03-01T12:00:00Z",
			cols: []col{
				{"id", q(fmt.Sprintf("token%020d", i+1))},
				{"token", q(fmt.Sprintf("tok-%s-%d", owner.username, i+1))},
				{"hash", q(fmt.Sprintf("%064x", i+1))},
				{"userId", q(owner.id)},
				{"appId", q("app000000000000000000000001")},
				{"lastUsedAt", q("2026-03-01T12:00:00Z")},
				{"session", q(fmt.Sprintf("sess-%s", owner.username))},
				{"name", q("the token of " + owner.username)},
				{"description", q("")},
				{"iconUrl", q("")},
				{"permission", "'{read}'::character varying[]"},
			},
		})

	}

	return rows
}

// migrationRows builds the bookkeeping of the migrations of the instance.
//
// The upstream backend writes it with TypeORM, and the copy reads it to learn
// how far the schema of the source drifted.
func migrationRows(last int64, name string) []row {
	return []row{
		{
			table: "migrations",
			cols: []col{
				{"name", q("Init")},
				{"timestamp", "1000000000000"},
			},
		},
		{
			table: "migrations",
			cols: []col{
				{"name", q(name)},
				{"timestamp", fmt.Sprintf("%d", last)},
			},
		},
	}
}

// argon2id returns the hash of plain in the modular crypt format, with the
// parameters that the forks write.
func argon2id(plain string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	digest := argon2.IDKey([]byte(plain), salt, 3, 64*1024, 4, 32)
	return fmt.Sprintf("$argon2id$v=19$m=65536,t=3,p=4$%s$%s",
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(digest)), nil
}

// q quotes a value of SQL.
func q(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

// quote quotes a name of SQL.
func quote(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// nullable quotes a value of SQL, or writes NULL when it is empty.
func nullable(value string) string {
	if value == "" {
		return "NULL"
	}
	return q(value)
}

// arrayOf renders an array of character varying.
func arrayOf(values []string) string {
	if len(values) == 0 {
		return "'{}'::character varying[]"
	}
	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, q(value))
	}
	return "ARRAY[" + strings.Join(parts, ", ") + "]::character varying[]"
}

// intArrayOf renders an array of integer.
func intArrayOf(values []int) string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, fmt.Sprintf("%d", value))
	}
	return "ARRAY[" + strings.Join(parts, ", ") + "]::integer[]"
}

// jsonCounts renders the counts of the reactions of a note as the port keeps
// them.
func jsonCounts(counts map[string]int) string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make(map[string]int, len(counts))
	for _, key := range keys {
		out[key] = counts[key]
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		panic("seedgen: the counts of the reactions: " + err.Error())
	}
	return string(encoded)
}
