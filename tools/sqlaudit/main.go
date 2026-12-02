/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 *
 * Command sqlaudit inventories the SQL that the Go sources carry, and
 * guards the inventory against regression.
 *
 * The zero plan (docs/plan/sql-zero-plan.md) says the Go sources of the
 * port must not carry handwritten SQL: the queries of the business live
 * in sql/ and are compiled by sqlc, the migrations are consumed as
 * controlled assets, and the rest is gone. Claiming that state without a
 * way to recount it would be a promise nobody can check, so this command
 * is the recount.
 *
 * It walks the Go sources and reports three kinds of findings:
 *
 *   - sql:   a string expression that reads like SQL, either a literal
 *            that starts with a statement verb or a concatenation that
 *            carries a grammar word anywhere in its parts, which is how
 *            the dynamic builders of the chart and the migration tool
 *            phrase their queries;
 *   - call:  a call to the raw surface of the driver (Exec, Query,
 *            QueryRow, SendBatch, CopyFrom, Batch.Queue), which is how a
 *            query reaches the database even when its string travels;
 *   - import: a file that imports pgx at all, so that the reach of the
 *            driver stays a counted fact instead of an assumption.
 *
 * The scan is syntactic. It does not follow types, so it does not see a
 * query that travels through a variable it cannot trace, and the
 * baselined calls name their wrapper without proving the receiver. The
 * audited baseline is the compensation; the limitations are written in
 * the plan instead of hidden.
 *
 * Every finding has to be written down in the baseline with what it is:
 * generated code, a consumer of a controlled asset, a pending dynamic
 * site of the plan, or a false positive such as an HTTP route that
 * merely starts with DELETE. The audit is per finding, never per
 * directory, so a whole tree cannot be waved through. Findings are
 * keyed by the normalized text of the expression, so a moved line stays
 * the same finding and a changed query becomes a new one that has to be
 * audited again.
 *
 * Usage:
 *   go run ./tools/sqlaudit              print the findings
 *   go run ./tools/sqlaudit -check       compare against the baseline
 *   go run ./tools/sqlaudit -baseline X  use another baseline file
 */
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// headVerbs are the statement verbs a SQL text usually starts with. The
// match is case sensitive on purpose: the routes of the HTTP surface
// and the prose of the logs are lowercase or mixed, and every false
// positive they spare is a baseline entry that does not have to be
// audited by hand.
var headVerbs = []string{
	"SELECT", "INSERT", "UPDATE", "DELETE", "WITH", "CREATE", "ALTER",
	"DROP", "TRUNCATE", "ANALYZE", "VACUUM", "EXPLAIN", "COPY", "GRANT",
	"REVOKE", "BEGIN", "COMMIT", "ROLLBACK", "SAVEPOINT", "RELEASE",
	"LOCK", "REFRESH", "REINDEX", "CLUSTER", "DISCARD", "NOTIFY",
	"LISTEN", "UNLISTEN", "PREPARE", "EXECUTE", "DEALLOCATE", "DECLARE",
	"FETCH", "CLOSE", "SHOW", "RESET", "SET", "CALL", "CHECKPOINT",
	"IMPORT", "COMMENT",
}

// fragRe finds the words of the SQL grammar inside the parts of a
// concatenation, where the verb of the statement is often not what the
// source opens with: a builder that starts with a joined list still has
// to say FROM somewhere.
var fragRe = regexp.MustCompile(`\b(FROM|INSERT|UPDATE|DELETE|JOIN|RETURNING|CONFLICT|CREATE|ALTER|DROP|TRUNCATE|EXTENSION|CONCURRENTLY|VACUUM|ANALYZE|VALUES|GROUP BY|ORDER BY)\b`)

// driverMethods are the calls through which a query reaches the
// database, on the driver or on any wrapper that passes it through.
var driverMethods = map[string]bool{
	"Exec": true, "Query": true, "QueryRow": true,
	"SendBatch": true, "CopyFrom": true, "Queue": true,
}

var genMarkerRe = regexp.MustCompile(`(?m)^// Code generated .* DO NOT EDIT\.$`)

// A Hit is one finding of the scan.
type Hit struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Kind    string `json:"kind"`
	Verb    string `json:"verb"`
	Snippet string `json:"snippet"`
	Key     string `json:"key"`
}

// An Entry is the audited state of one finding. Count carries how many
// identical findings one place yields, which happens when a line calls
// the same query twice; the audit is of the place, and the gate matches
// the count so that a third copy has to be audited again.
type Entry struct {
	File        string `json:"file"`
	Key         string `json:"key"`
	Line        int    `json:"line"`
	Count       int    `json:"count,omitempty"`
	Disposition string `json:"disposition"`
	Note        string `json:"note"`
}

// A Baseline is the audit of record. Version exists so a change of the
// key scheme can retire the old entries instead of silently matching.
type Baseline struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
}

type scanner struct {
	fset *token.FileSet
	file string // relative path of the file being scanned
	src  []byte // source of the file being scanned
	hits []Hit
}

func main() {
	check := flag.Bool("check", false, "compare the findings against the baseline instead of printing them")
	baselinePath := flag.String("baseline", "tools/sqlaudit/baseline.json", "path of the baseline of the audit")
	flag.Parse()

	s := &scanner{fset: token.NewFileSet()}
	if err := s.walk(); err != nil {
		fmt.Fprintf(os.Stderr, "sqlaudit: %v\n", err)
		os.Exit(2)
	}
	sortHits(s.hits)

	if *check {
		os.Exit(runCheck(*baselinePath, s.hits))
	}
	for _, h := range s.hits {
		fmt.Printf("%s:%d %s %s %s\n", h.File, h.Line, h.Kind, h.Verb, h.Snippet)
	}
	fmt.Fprintf(os.Stderr, "sqlaudit: %d findings\n", len(s.hits))
}

func (s *scanner) walk() error {
	// The module sits at the root of the workspace, which also holds the
	// client, the artifacts and the scratch directories. The sources of the
	// port are the three directories below.
	for _, root := range []string{"cmd", "internal", "tools"} {
		if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				name := d.Name()
				// The scanner does not read itself or its baseline, the
				// fixtures the tooling ignores, or anything hidden.
				if name == ".git" || name == "testdata" || name == "sqlaudit" || strings.HasPrefix(name, ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") {
				return nil
			}
			return s.scan(path)
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *scanner) scan(path string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	// Generated files are excluded by their marker, never by their
	// directory: the exclusion holds only where a consistency gate
	// regenerates the file and would catch an edited one.
	if genMarkerRe.Match(src) {
		return nil
	}
	f, err := parser.ParseFile(s.fset, path, src, 0)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	s.file, s.src = path, src

	for _, imp := range f.Imports {
		if strings.Contains(imp.Path.Value, "jackc/pgx") {
			s.add(s.fset.Position(f.Pos()).Line, "import", "pgx", "import \"github.com/jackc/pgx/...\"")
			break
		}
	}

	s.stmt(f, false)
	return nil
}

func (s *scanner) add(line int, kind, verb, snippet string) {
	// The verb is one word for the sake of the text form of a finding:
	// the grammar words that come with a space, like ORDER BY, would
	// shift the fields of every reader of that form.
	if fields := strings.Fields(verb); len(fields) > 1 {
		verb = fields[0]
	}
	norm := normalize(snippet)
	sum := sha256.Sum256([]byte(kind + "\x00" + norm))
	s.hits = append(s.hits, Hit{
		File:    s.file,
		Line:    line,
		Kind:    kind,
		Verb:    verb,
		Snippet: norm,
		Key:     hex.EncodeToString(sum[:])[:16],
	})
}

// normalize collapses the whitespace of a finding so that its key
// survives a reformat that does not change the text.
func normalize(snippet string) string {
	out := strings.TrimSpace(strings.Join(strings.Fields(snippet), " "))
	if len(out) > 300 {
		out = out[:300]
	}
	return out
}

func sortHits(hits []Hit) {
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].File != hits[j].File {
			return hits[i].File < hits[j].File
		}
		if hits[i].Line != hits[j].Line {
			return hits[i].Line < hits[j].Line
		}
		return hits[i].Key < hits[j].Key
	})
}

// stmt walks the tree. inConcat says the node sits inside a string
// concatenation whose root has already been reported, so its literal
// parts must not be reported twice.
func (s *scanner) stmt(n ast.Node, inConcat bool) {
	if n == nil {
		return
	}
	switch v := n.(type) {
	case *ast.BasicLit:
		if v.Kind == token.STRING && !inConcat {
			s.eval(v.Pos(), v.End())
		}
	case *ast.ParenExpr:
		s.stmt(v.X, inConcat)
	case *ast.BinaryExpr:
		concat := v.Op == token.ADD && hasStringLit(v.X) && hasStringLit(v.Y)
		if concat && !inConcat {
			s.eval(v.Pos(), v.End())
		}
		s.stmt(v.X, inConcat || concat)
		s.stmt(v.Y, inConcat || concat)
	case *ast.CallExpr:
		if sel, ok := v.Fun.(*ast.SelectorExpr); ok && driverMethods[sel.Sel.Name] {
			s.add(s.fset.Position(v.Pos()).Line, "call", sel.Sel.Name, s.text(v.Pos(), v.End()))
		}
		s.stmt(v.Fun, false)
		for _, arg := range v.Args {
			s.stmt(arg, false)
		}
	default:
		for _, child := range children(n) {
			s.stmt(child, false)
		}
	}
}

// eval reports a string expression, a lone literal or the root of a
// concatenation, when the text it carries reads like SQL.
func (s *scanner) eval(pos, end token.Pos) {
	text := s.text(pos, end)
	if verb, ok := matchSQL(strings.TrimLeft(text, " \t\n\r()`\"")); ok {
		s.add(s.fset.Position(pos).Line, "sql", verb, text)
	}
}

// text reads the source between two positions. It is used instead of
// the literal value so that a concatenation reads as one text.
func (s *scanner) text(pos, end token.Pos) string {
	start := s.fset.Position(pos).Offset
	stop := s.fset.Position(end).Offset
	if start < 0 || stop > len(s.src) || start >= stop {
		return ""
	}
	return string(s.src[start:stop])
}

// matchSQL says whether a text reads like SQL and which verb gives it
// away: the head of the text for a statement, any grammar word in it
// for a part of a concatenation.
func matchSQL(text string) (string, bool) {
	for _, verb := range headVerbs {
		if text == verb || strings.HasPrefix(text, verb+" ") || strings.HasPrefix(text, verb+"\n") || strings.HasPrefix(text, verb+"\t") {
			return verb, true
		}
	}
	if m := fragRe.FindString(text); m != "" {
		return m, true
	}
	return "", false
}

func hasStringLit(n ast.Node) bool {
	found := false
	ast.Inspect(n, func(c ast.Node) bool {
		if lit, ok := c.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			found = true
		}
		return !found
	})
	return found
}

// children returns the direct children of a node. The scanner has its
// own case for the shapes it treats specially; anything else is walked
// generically so a new syntax form cannot hide a query from the count.
func children(n ast.Node) []ast.Node {
	var out []ast.Node
	ast.Inspect(n, func(c ast.Node) bool {
		if c == n {
			return true
		}
		out = append(out, c)
		return false
	})
	return out
}

func runCheck(baselinePath string, hits []Hit) int {
	raw, err := os.ReadFile(baselinePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sqlaudit: %v\n", err)
		return 2
	}
	var base Baseline
	if err := json.Unmarshal(raw, &base); err != nil {
		fmt.Fprintf(os.Stderr, "sqlaudit: %s: %v\n", baselinePath, err)
		return 2
	}
	if base.Version != 1 {
		fmt.Fprintf(os.Stderr, "sqlaudit: %s: baseline version %d, want 1\n", baselinePath, base.Version)
		return 2
	}
	known := make(map[string]int, len(base.Entries))
	for _, e := range base.Entries {
		if e.Disposition == "" {
			fmt.Fprintf(os.Stderr, "sqlaudit: no disposition %s %s\n", e.File, e.Key[:8])
			continue
		}
		n := e.Count
		if n == 0 {
			n = 1
		}
		known[e.File+"\x00"+e.Key] += n
	}

	counts := map[string]int{}
	for _, h := range hits {
		counts[h.Kind]++
	}
	seen := map[string]int{}
	for _, h := range hits {
		seen[h.File+"\x00"+h.Key]++
	}
	unaudited, stale := 0, 0
	for k, n := range seen {
		if n <= known[k] {
			continue
		}
		unaudited += n - known[k]
		for _, h := range hits {
			if h.File+"\x00"+h.Key == k {
				fmt.Fprintf(os.Stderr, "sqlaudit: unaudited %s:%d %s %s %s\n", h.File, h.Line, h.Kind, h.Verb, h.Snippet)
				break
			}
		}
	}
	for _, e := range base.Entries {
		n := e.Count
		if n == 0 {
			n = 1
		}
		if n > seen[e.File+"\x00"+e.Key] {
			stale += n - seen[e.File+"\x00"+e.Key]
			fmt.Fprintf(os.Stderr, "sqlaudit: stale %s %s %s (%s)\n", e.File, e.Key[:8], e.Disposition, e.Note)
		}
	}

	fmt.Fprintf(os.Stderr, "sqlaudit: %d findings (%d sql, %d call, %d import), %d unaudited, %d stale\n",
		len(hits), counts["sql"], counts["call"], counts["import"], unaudited, stale)

	if unaudited > 0 || stale > 0 {
		fmt.Fprintf(os.Stderr, "sqlaudit: the count does not match the audit; extend the baseline or fix the sources\n")
		return 1
	}
	return 0
}
