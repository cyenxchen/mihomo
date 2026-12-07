// Package forkcheck holds repository-level checks for the fork.
package forkcheck

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const root = "../.."

var (
	mdLink   = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	codeSpan = regexp.MustCompile("`([^`\n]+)`")
	// pkg.Ident or dir/pkg.Ident, optionally followed by more selectors or a call.
	goRef = regexp.MustCompile(`^((?:[a-z0-9_]+/)*)([a-z][a-z0-9_]*)\.([A-Za-z_][A-Za-z0-9_]*)`)
)

func docFiles(t *testing.T) []string {
	files := []string{"AGENTS.md", "README.md"}
	matches, err := filepath.Glob(filepath.Join(root, "docs", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range matches {
		rel, _ := filepath.Rel(root, m)
		files = append(files, rel)
	}
	return files
}

// TestDocReferencesExist keeps pointer-style docs honest: every relative link,
// repository path and Go identifier they mention must still exist.
func TestDocReferencesExist(t *testing.T) {
	idx := newPackageIndex(t)
	for _, doc := range docFiles(t) {
		data, err := os.ReadFile(filepath.Join(root, doc))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		for _, m := range mdLink.FindAllStringSubmatch(text, -1) {
			target := strings.SplitN(m[1], "#", 2)[0]
			if target == "" || strings.Contains(target, "://") {
				continue
			}
			if _, err := os.Stat(filepath.Join(root, filepath.Dir(doc), target)); err != nil {
				t.Errorf("%s: broken link %q", doc, m[1])
			}
		}
		for _, m := range codeSpan.FindAllStringSubmatch(text, -1) {
			if msg := idx.check(m[1]); msg != "" {
				t.Errorf("%s: `%s` %s", doc, m[1], msg)
			}
		}
	}
}

type packageIndex struct {
	t      *testing.T
	topDir map[string]bool
	byName map[string][]string // package dir basename -> repo-relative dirs
	stdlib map[string]bool
	decls  map[string]map[string]bool
}

func newPackageIndex(t *testing.T) *packageIndex {
	idx := &packageIndex{t: t, topDir: map[string]bool{}, byName: map[string][]string{}, stdlib: map[string]bool{}, decls: map[string]map[string]bool{}}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			idx.topDir[e.Name()] = true
		}
	}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "test" || name == "testdata") {
				return filepath.SkipDir
			}
			if gofiles, _ := filepath.Glob(filepath.Join(path, "*.go")); len(gofiles) > 0 {
				rel, _ := filepath.Rel(root, path)
				idx.byName[name] = append(idx.byName[name], rel)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = filepath.WalkDir(filepath.Join(build.Default.GOROOT, "src"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		switch d.Name() {
		case "cmd", "vendor", "internal", "testdata":
			return filepath.SkipDir
		}
		idx.stdlib[d.Name()] = true
		return nil
	})
	return idx
}

// check returns a non-empty reason when span names a repository path or Go
// identifier that does not exist. Spans that are neither are ignored.
func (idx *packageIndex) check(span string) string {
	span = strings.TrimSuffix(strings.TrimSpace(span), "/")
	first := strings.SplitN(span, "/", 2)[0]
	if strings.Contains(span, "/") && idx.topDir[first] && !strings.ContainsAny(span, " (") {
		if matches, _ := filepath.Glob(filepath.Join(root, span)); len(matches) > 0 {
			return ""
		}
	}
	m := goRef.FindStringSubmatch(span)
	if m == nil {
		if strings.Contains(span, "/") && idx.topDir[first] && !strings.ContainsAny(span, " (") {
			return "names a missing path"
		}
		return ""
	}
	dirPrefix, pkg, ident := m[1], m[2], m[3]
	var dirs []string
	if dirPrefix != "" {
		if !idx.topDir[strings.SplitN(dirPrefix, "/", 2)[0]] {
			return ""
		}
		dirs = []string{filepath.Join(dirPrefix, pkg)}
	} else {
		if idx.stdlib[pkg] {
			return ""
		}
		dirs = idx.byName[pkg]
		if len(dirs) == 0 {
			return ""
		}
	}
	for _, dir := range dirs {
		if idx.declared(dir)[ident] {
			return ""
		}
	}
	return "names a missing Go identifier in " + strings.Join(dirs, ", ")
}

func (idx *packageIndex) declared(dir string) map[string]bool {
	if names, ok := idx.decls[dir]; ok {
		return names
	}
	names := map[string]bool{}
	idx.decls[dir] = names
	files, _ := filepath.Glob(filepath.Join(root, dir, "*.go"))
	fset := token.NewFileSet()
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, file, nil, parser.SkipObjectResolution)
		if err != nil {
			idx.t.Fatal(err)
		}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				// Docs refer to methods of package singletons as pkg.Method.
				names[d.Name.Name] = true
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						names[s.Name.Name] = true
					case *ast.ValueSpec:
						for _, n := range s.Names {
							names[n.Name] = true
						}
					}
				}
			}
		}
	}
	return names
}

func TestDocReferenceCheckerDetectsDrift(t *testing.T) {
	idx := newPackageIndex(t)
	for span, broken := range map[string]bool{
		"config.ExpandDeviceOverrides":          false,
		"config.ExpandDeviceOverridez":          true,
		"component/netenv.Default.Report(ctx)":  false,
		"component/netenv.Defaultt.Report(ctx)": true,
		"adapter/outbound/tailscale*.go":        false,
		"adapter/outbound/tailscayle*.go":       true,
		"hub/fork_device_reload_test.go":        false,
		"net.DefaultResolver":                   false,
		"select.default":                        false,
		"outbound.NotifyTailscaleNetworkChange": false,
		"executor.ApplyConfigWithListenerz":     true,
	} {
		if got := idx.check(span) != ""; got != broken {
			t.Errorf("check(%q) broken=%v, want %v", span, got, broken)
		}
	}
}
