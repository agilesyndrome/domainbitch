package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestGoReleaserConfig(t *testing.T) {
	data, err := os.ReadFile(".goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Version int `yaml:"version"`
		Builds  []struct {
			Main    string   `yaml:"main"`
			Goos    []string `yaml:"goos"`
			Goarch  []string `yaml:"goarch"`
			Ldflags []string `yaml:"ldflags"`
		} `yaml:"builds"`
		Brews []struct {
			SkipUpload bool `yaml:"skip_upload"`
		} `yaml:"homebrew_casks"`
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Version != 2 {
		t.Errorf("goreleaser config version = %d, want 2", cfg.Version)
	}
	if len(cfg.Builds) != 1 {
		t.Fatalf("expected one build, got %d", len(cfg.Builds))
	}
	b := cfg.Builds[0]
	if b.Main != "." {
		t.Errorf("builds.main = %q, want \".\"", b.Main)
	}
	for _, osName := range []string{"linux", "darwin", "windows"} {
		found := false
		for _, g := range b.Goos {
			if g == osName {
				found = true
			}
		}
		if !found {
			t.Errorf("missing GOOS %s", osName)
		}
	}
	for _, arch := range []string{"amd64", "arm64"} {
		found := false
		for _, g := range b.Goarch {
			if g == arch {
				found = true
			}
		}
		if !found {
			t.Errorf("missing GOARCH %s", arch)
		}
	}
	if len(b.Goos)*len(b.Goarch) != 6 {
		t.Errorf("release matrix must be exactly 6 targets, got %d", len(b.Goos)*len(b.Goarch))
	}
	joined := strings.Join(b.Ldflags, " ")
	if !strings.Contains(joined, "github.com/agilesyndrome/domainbitch/cmd.Version={{.Version}}") {
		t.Errorf("version ldflag missing: %q", joined)
	}
	if len(cfg.Brews) != 1 || !cfg.Brews[0].SkipUpload {
		t.Errorf("homebrew must exist but stay disabled until a tap exists: %+v", cfg.Brews)
	}
}

func TestMakefileDrivesEverythingLocally(t *testing.T) {
	data, err := os.ReadFile("Makefile")
	if err != nil {
		t.Fatal(err)
	}
	mk := string(data)
	for _, target := range []string{"build:", "test:", "vet:", "lint:", "check:", "snapshot:", "verify:", "release:", "clean:"} {
		if !strings.Contains(mk, target) {
			t.Errorf("Makefile missing target %s", strings.TrimSuffix(target, ":"))
		}
	}
	if !strings.Contains(mk, "check: vet test lint") {
		t.Error("check must run vet, test and lint")
	}
	if !strings.Contains(mk, "release --clean") {
		t.Error("release must push work into goreleaser (release --clean)")
	}
	if !strings.Contains(mk, "gh auth token") {
		t.Error("upload auth must come from gh")
	}
	if !strings.Contains(mk, "$(GORELEASER) release") {
		t.Error("publishing must be a goreleaser command")
	}
	for _, mode := range []string{"v[0-9]*", "patch)", "minor)", "major)"} {
		if !strings.Contains(mk, mode) {
			t.Errorf("__next-tag must handle %s", mode)
		}
	}
}

func TestNoCIConfigurationAnywhere(t *testing.T) {
	if _, err := os.Stat(".github"); !os.IsNotExist(err) {
		t.Error("no .github directory may exist — there is no CI, on purpose")
	}
	for _, f := range []string{".gitlab-ci.yml", "Jenkinsfile", "azure-pipelines.yml", ".drone.yml", ".circleci"} {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Errorf("CI config %s must not exist", f)
		}
	}
}

func TestREADMEDocumentsTheEssentials(t *testing.T) {
	data, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	for _, want := range []string{
		"## Install",
		"go install",
		"CLOUDFLARE_API_TOKEN",
		"CLOUDFLARE_ACCOUNT_ID",
		"--dry-run",
		"--json",
		"github.com/agilesyndrome/domainbitch",
		"make release",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("README missing %q", want)
		}
	}
}

// prodGoFiles walks the repo's Go sources, skipping tests and testdata.
func prodGoFiles(t *testing.T) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "testdata" || d.Name() == "dist" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, "_test.go") || !strings.HasSuffix(path, ".go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[path] = data
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestFunctionSizeBudget(t *testing.T) {
	const budget = 80 // lines per function body, documented in the plan
	for path, data := range prodGoFiles(t) {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, data, 0)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			start := fset.Position(fn.Body.Pos()).Line
			end := fset.Position(fn.Body.End()).Line
			if lines := end - start + 1; lines > budget {
				t.Errorf("%s: function %s is %d lines (budget %d)", path, fn.Name.Name, lines, budget)
			}
		}
	}
}

func TestShortcutCommentsCarryUpgradePath(t *testing.T) {
	for path, data := range prodGoFiles(t) {
		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			if !strings.Contains(line, "shortcut:") {
				continue
			}
			// Collect the whole contiguous comment block for context.
			block := ""
			for j := i; j < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[j]), "//"); j++ {
				block += strings.TrimPrefix(strings.TrimSpace(lines[j]), "//") + " "
			}
			if !strings.Contains(block, ", upgrade when") {
				t.Errorf("%s:%d: shortcut must state its upgrade path: %s", path, i+1, strings.TrimSpace(block))
			}
		}
	}
}
