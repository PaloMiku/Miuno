/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package app

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// transportRoots are the trees that serve a protocol.
var transportRoots = []string{
	"internal/server",
}

// transportExceptions are packages that hold no state of the instance: the
// proxy of the media, the reader of the feeds and the provider of the captcha
// are configured by the transport that uses them.
var transportExceptions = map[string]bool{
	"proxy":   true,
	"rss":     true,
	"captcha": true,
}

// wiringSetters are the package level registrations that only the composition
// root may make: the packers of the notifications and of the accounts, and the
// stores of the charts and of the rankings. A second writer would make the
// state of the instance depend on the order of the start up.
//
// The settings of the process are not here: SetEnabled of the reaction
// buffering, SetEmailChecker, the setters of the mail and of the push, and
// SetContainerLimits are changed by the operator at run time.
var wiringSetters = map[string]bool{
	"SetNotePacker":              true,
	"SetChatInvitationPacker":    true,
	"SetChartPool":               true,
	"SetAllowInsecureFederation": true,
	"SetDefaultStore":            true,
	"SetChartRedis":              true,
}

// depsDatabaseFields are the api.Deps fields that hand a database handle to the
// transport. A handler that reads one carries a rule of a domain instead of
// asking the service of that domain for it.
var depsDatabaseFields = map[string]bool{
	"Queries": true,
	"Pool":    true,
}

// TestTransportBuildsNoService checks that the transport builds no service of a
// domain. The composition root builds it and hands it over in api.Deps.
func TestTransportBuildsNoService(t *testing.T) {
	root := repositoryRoot(t)
	for _, tree := range transportRoots {
		walk(t, filepath.Join(root, tree), func(fset *token.FileSet, path string, file *ast.File) {
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				selector, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || selector.Sel.Name != "NewService" {
					return true
				}
				pkg, ok := selector.X.(*ast.Ident)
				if !ok || transportExceptions[pkg.Name] {
					return true
				}
				t.Errorf("%s: the transport builds a service of %s; the composition root builds it and hands it over in api.Deps",
					fset.Position(call.Pos()), pkg.Name)
				return true
			})
		})
	}
}

// TestOnlyCompositionRootInstallsProcessRegistrations checks that the process
// level registrations are installed in one place.
func TestOnlyCompositionRootInstallsProcessRegistrations(t *testing.T) {
	root := repositoryRoot(t)
	walk(t, filepath.Join(root, "internal"), func(fset *token.FileSet, path string, file *ast.File) {
		if strings.HasSuffix(path, filepath.Join("internal", "app", "app.go")) {
			return
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !wiringSetters[selector.Sel.Name] {
				return true
			}
			t.Errorf("%s: %s is installed outside the composition root", fset.Position(call.Pos()), selector.Sel.Name)
			return true
		})
	})
}

// TestTransportDatabaseReads keeps the direct reads of the database in the
// transport inside a reviewed baseline. A new read is refused; the existing
// ones are lowered domain by domain by P2-1.
func TestTransportDatabaseReads(t *testing.T) {
	root := repositoryRoot(t)
	got := transportDatabaseReadInventory(t, filepath.Join(root, "internal", "server"))
	snapshotPath := filepath.Join(root, "internal", "app", "testdata", "transport-database-reads.txt")
	compareInventory(t, "read of the database in the transport", snapshotPath, got)
}

// TestCoreServiceConstructorSnapshot makes every constructor call inside the
// core tree an explicit architectural decision. A new nested service is an
// object outside the graph of app.Build, so its caller belongs in the
// inventory.
func TestCoreServiceConstructorSnapshot(t *testing.T) {
	root := repositoryRoot(t)
	got := coreServiceConstructorInventory(t, filepath.Join(root, "internal", "core"))
	snapshotPath := filepath.Join(root, "internal", "app", "testdata", "core-service-constructors.txt")
	compareInventory(t, "constructor of a core service", snapshotPath, got)
}

// compareInventory compares an inventory against its snapshot and reports both
// directions of the difference.
func compareInventory(t *testing.T, what, snapshotPath string, got []string) {
	t.Helper()

	snapshot, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatalf("read the snapshot of the %s: %v", what, err)
	}
	want := strings.Fields(string(snapshot))
	if len(want) == 0 {
		t.Fatalf("the snapshot of the %s is empty", what)
	}

	gotSet := make(map[string]bool, len(got))
	for _, entry := range got {
		gotSet[entry] = true
	}
	wantSet := make(map[string]bool, len(want))
	for _, entry := range want {
		wantSet[entry] = true
	}

	var missingFromSource, missingFromSnapshot []string
	for _, entry := range want {
		if !gotSet[entry] {
			missingFromSnapshot = append(missingFromSnapshot, entry)
		}
	}
	for _, entry := range got {
		if !wantSet[entry] {
			missingFromSource = append(missingFromSource, entry)
		}
	}
	if len(missingFromSource) == 0 && len(missingFromSnapshot) == 0 {
		return
	}

	t.Errorf("the inventory of the %s changed; review and update %s", what, snapshotPath)
	for _, entry := range missingFromSnapshot {
		t.Errorf("snapshot entry has no source call: %s", entry)
	}
	for _, entry := range missingFromSource {
		t.Errorf("source call is absent from snapshot: %s", entry)
	}
}

// transportDatabaseReadInventory returns a sorted, line-number-free inventory of
// every read of a Deps database field in production Go source under root.
func transportDatabaseReadInventory(t *testing.T, root string) []string {
	t.Helper()

	fset := token.NewFileSet()
	counts := make(map[string]int)

	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		spans := functionSpans(fset, file)

		ast.Inspect(file, func(n ast.Node) bool {
			selector, ok := n.(*ast.SelectorExpr)
			if !ok || !depsDatabaseFields[selector.Sel.Name] {
				return true
			}
			holder, ok := selector.X.(*ast.SelectorExpr)
			if !ok || (holder.Sel.Name != "Deps" && holder.Sel.Name != "deps") {
				return true
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return true
			}
			key := filepath.ToSlash(rel) + "|" + enclosingFunction(spans, selector.Pos()) + "|" + selector.Sel.Name
			counts[key]++
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk the transport tree: %v", err)
	}

	return sortInventory(counts)
}

// coreServiceConstructorInventory returns a sorted, line-number-free inventory
// of every NewService call in production Go source under internal/core.
func coreServiceConstructorInventory(t *testing.T, root string) []string {
	t.Helper()

	fset := token.NewFileSet()
	counts := make(map[string]int)

	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		spans := functionSpans(fset, file)

		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			var callee string
			switch fn := call.Fun.(type) {
			case *ast.SelectorExpr:
				if fn.Sel.Name != "NewService" {
					return true
				}
				var rendered bytes.Buffer
				_ = printer.Fprint(&rendered, fset, fn)
				callee = rendered.String()
			case *ast.Ident:
				if fn.Name != "NewService" {
					return true
				}
				callee = fn.Name
			default:
				return true
			}

			rel, err := filepath.Rel(root, path)
			if err != nil {
				return true
			}
			key := filepath.ToSlash(rel) + "|" + enclosingFunction(spans, call.Pos()) + "|" + callee
			counts[key]++
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk the core tree: %v", err)
	}

	return sortInventory(counts)
}

// functionSpan is the body range of a declared function, with the receiver
// rendered into the name.
type functionSpan struct {
	name  string
	start token.Pos
	end   token.Pos
}

// functionSpans returns the declared functions of a file.
func functionSpans(fset *token.FileSet, file *ast.File) []functionSpan {
	var spans []functionSpan
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		name := fn.Name.Name
		if fn.Recv != nil && len(fn.Recv.List) > 0 {
			var receiver bytes.Buffer
			_ = printer.Fprint(&receiver, fset, fn.Recv.List[0].Type)
			name = "(" + receiver.String() + ")." + name
		}
		spans = append(spans, functionSpan{name: name, start: fn.Body.Pos(), end: fn.Body.End()})
	}
	return spans
}

// enclosingFunction returns the name of the smallest declared function around
// pos, or "<package>" for a position outside every function.
func enclosingFunction(spans []functionSpan, pos token.Pos) string {
	name := "<package>"
	var smallest token.Pos
	for _, span := range spans {
		if span.start > pos || pos > span.end {
			continue
		}
		size := span.end - span.start
		if smallest != 0 && size >= smallest {
			continue
		}
		smallest = size
		name = span.name
	}
	return name
}

// sortInventory renders the counts as sorted "key|count" entries.
func sortInventory(counts map[string]int) []string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	inventory := make([]string, 0, len(keys))
	for _, key := range keys {
		inventory = append(inventory, fmt.Sprintf("%s|%d", key, counts[key]))
	}
	return inventory
}

// repositoryRoot answers with the root of the module.
func repositoryRoot(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("the test cannot read its own path")
	}
	return filepath.Dir(filepath.Dir(filepath.Dir(file)))
}

// walk parses every Go file of a tree and hands it to the visitor.
func walk(t *testing.T, root string, visit func(fset *token.FileSet, path string, file *ast.File)) {
	t.Helper()

	fset := token.NewFileSet()
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		visit(fset, path, file)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
}
