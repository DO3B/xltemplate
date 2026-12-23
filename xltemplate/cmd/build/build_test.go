package build

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/filesys"
)

const patternsFlag = "--patterns"

func writeFile(t *testing.T, path, content string) string {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func initBuildTestGitRepo(t *testing.T) string {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}

	repoDir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()

		//nolint:gosec // Test helper runs git with fixed arguments inside t.TempDir().
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = repoDir

		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	runGit("init")
	runGit("config", "user.name", "Test User")
	runGit("config", "user.email", "test@example.com")

	writeFile(t, filepath.Join(repoDir, "src", "main.tmpl"), `{{include "greet" .}}`)
	writeFile(t, filepath.Join(repoDir, "patterns", "greet.tmpl"), `{{define "greet"}}Hello {{.name}}!{{end}}`)
	runGit("add", ".")
	runGit("commit", "-m", "initial")

	slashed := filepath.ToSlash(repoDir)
	if strings.HasPrefix(slashed, "/") {
		return "file://" + slashed
	}

	return "file:///" + slashed
}

func TestRun_SampleStyleAndIncludesPrecedence(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	commonPath := writeFile(t, filepath.Join(dir, "common.yaml"), "env: common\nshared: true\n")
	varsPath := writeFile(t, filepath.Join(dir, "variables.yaml"), `
:includes:
  - `+commonPath+`
env: main
books:
  - title: Birth
    collection: My Life
    authors:
      - A. Mitchel
      - F. Lu
  - title: Io ucciso
    authors:
      - G. Faletti
`)
	libDir := filepath.Join(dir, "lib")
	writeFile(t, filepath.Join(libDir, "library.tmpl"), `{{define "library"}}{{- range .}}{{.title}}{{with .collection}} (Part of {{.}} collection){{end}}
{{include "authors" .}}
{{end -}}{{end}}`)
	writeFile(t, filepath.Join(libDir, "recurse", "authors.tmpl"), `{{define "authors"}}Written by {{.authors | join ","}}{{end}}`)
	srcPath := writeFile(t, filepath.Join(dir, "demo.tmpl"), `env={{.env}} shared={{.shared}}
{{include "library" .books}}`)

	var out bytes.Buffer

	err := Run(Options{
		Source:    srcPath,
		Variables: varsPath,
		Patterns:  []string{libDir},
	}, filesys.MakeFsOnDisk(), &out)
	if err != nil {
		t.Fatalf("Run() failed: %v", err)
	}

	want := "env=main shared=true\nBirth (Part of My Life collection)\nWritten by A. Mitchel,F. Lu\nIo ucciso\nWritten by G. Faletti\n"
	if out.String() != want {
		t.Fatalf("Run() output = %q, want %q", out.String(), want)
	}
}

func TestRun_OutputFileAndNoPatternsOrVars(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srcPath := writeFile(t, filepath.Join(dir, "simple.tmpl"), "static content")
	outPath := filepath.Join(dir, "out.txt")

	err := Run(Options{
		Source: srcPath,
		Output: outPath,
	}, filesys.MakeFsOnDisk(), nil)
	if err != nil {
		t.Fatalf("Run() failed: %v", err)
	}

	//nolint:gosec // outPath is constructed inside t.TempDir().
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != "static content" {
		t.Fatalf("output file = %q, want %q", string(data), "static content")
	}
}

func TestRun_LocalGitSourceAndPatterns(t *testing.T) {
	t.Parallel()

	repoURL := initBuildTestGitRepo(t)
	dir := t.TempDir()
	varsPath := writeFile(t, filepath.Join(dir, "vars.yaml"), "name: Git\n")

	var out bytes.Buffer

	err := Run(Options{
		Source:    repoURL + "//src/main.tmpl",
		Variables: varsPath,
		Patterns:  []string{repoURL + "//patterns"},
	}, filesys.MakeFsOnDisk(), &out)
	if err != nil {
		t.Fatalf("Run() with git repo failed: %v", err)
	}

	if out.String() != "Hello Git!" {
		t.Fatalf("output = %q, want %q", out.String(), "Hello Git!")
	}
}

func TestNewCmdBuild_ConfigAndFlagMerge(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	p1 := filepath.Join(dir, "p1")
	p2 := filepath.Join(dir, "p2")
	writeFile(t, filepath.Join(p1, "one.tmpl"), `{{define "one"}}ONE{{end}}`)
	writeFile(t, filepath.Join(p2, "two.tmpl"), `{{define "two"}}TWO{{end}}`)
	srcFile := writeFile(t, filepath.Join(dir, "main.tmpl"), `{{.msg}}-{{include "one" .}}-{{include "two" .}}`)
	srcOverride := writeFile(t, filepath.Join(dir, "override.tmpl"), `OVERRIDE:{{.msg}}-{{include "one" .}}-{{include "two" .}}`)
	varsFile := writeFile(t, filepath.Join(dir, "vars.yaml"), "msg: hi\n")
	cfgFile := writeFile(t, filepath.Join(dir, "xltemplate.yaml"), `
source: `+srcFile+`
variables: `+varsFile+`
patterns:
  - `+p1+`
`)

	t.Run("config file only", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer

		cmd := NewCmdBuild(filesys.MakeFsOnDisk(), &out)
		cmd.SetArgs([]string{cfgFile, patternsFlag, p2})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() failed: %v", err)
		}

		if out.String() != "hi-ONE-TWO" {
			t.Fatalf("output = %q, want %q", out.String(), "hi-ONE-TWO")
		}
	})

	t.Run("cli flag overrides source and appends patterns", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer

		cmd := NewCmdBuild(filesys.MakeFsOnDisk(), &out)
		cmd.SetArgs([]string{cfgFile, "--source", srcOverride, patternsFlag, p2})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() failed: %v", err)
		}

		if out.String() != "OVERRIDE:hi-ONE-TWO" {
			t.Fatalf("output = %q, want %q", out.String(), "OVERRIDE:hi-ONE-TWO")
		}
	})

	t.Run("cli flags only", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer

		cmd := NewCmdBuild(filesys.MakeFsOnDisk(), &out)
		cmd.SetArgs([]string{"--source", srcFile, "--variables", varsFile, patternsFlag, p1, patternsFlag, p2})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() failed: %v", err)
		}

		if out.String() != "hi-ONE-TWO" {
			t.Fatalf("output = %q, want %q", out.String(), "hi-ONE-TWO")
		}
	})
}

func TestNormalizeYAMLValue(t *testing.T) {
	t.Parallel()

	in := map[string]any{
		"nested": map[any]any{
			1: "one",
			"list": []any{
				map[any]any{true: "yes"},
			},
		},
		"plain": "value",
	}

	got, ok := normalizeYAMLValue(in).(map[string]any)
	if !ok {
		t.Fatalf("expected map[string]any at root")
	}

	nested, ok := got["nested"].(map[string]any)
	if !ok {
		t.Fatalf("expected map[string]any at nested")
	}

	if nested["1"] != "one" {
		t.Fatalf("nested[\"1\"] = %v, want \"one\"", nested["1"])
	}

	list, ok := nested["list"].([]any)
	if !ok {
		t.Fatalf("expected []any at nested.list")
	}

	elem, ok := list[0].(map[string]any)
	if !ok {
		t.Fatalf("expected map[string]any at nested.list[0]")
	}

	if elem["true"] != "yes" {
		t.Fatalf("elem[\"true\"] = %v, want \"yes\"", elem["true"])
	}
}

func TestLoadYamlFromFile_EmptyFile(t *testing.T) {
	t.Parallel()

	path := writeFile(t, filepath.Join(t.TempDir(), "empty.yaml"), "")

	got, err := loadYamlFromFile(path)
	if err != nil {
		t.Fatalf("loadYamlFromFile failed: %v", err)
	}

	if len(got) != 0 {
		t.Fatalf("got %v, want empty map", got)
	}
}

func TestReadPatternDirectory_SkipsGitDir(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.tmpl"), "a")
	writeFile(t, filepath.Join(dir, "sub", "b.tmpl"), "b")
	writeFile(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main")

	files, err := readPatternDirectory(dir)
	if err != nil {
		t.Fatalf("readPatternDirectory failed: %v", err)
	}

	if len(files) != 2 {
		t.Fatalf("got %d files (%v), want 2", len(files), files)
	}

	for _, f := range files {
		if strings.Contains(f, ".git") {
			t.Fatalf("expected .git file to be skipped, got %q", f)
		}
	}
}

func TestBuild_ErrorCases(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	fSys := filesys.MakeFsOnDisk()
	validSrc := writeFile(t, filepath.Join(dir, "valid.tmpl"), "ok")
	badSrc := writeFile(t, filepath.Join(dir, "bad.tmpl"), "{{if .x}}")
	badYAML := writeFile(t, filepath.Join(dir, "bad.yaml"), ":\n  - [unclosed")
	nonListIncludes := writeFile(t, filepath.Join(dir, "nonlist.yaml"), ":includes: not-a-list\n")
	nonStringInclude := writeFile(t, filepath.Join(dir, "nonstring.yaml"), ":includes:\n  - 123\n")
	missingInclude := writeFile(t, filepath.Join(dir, "missinginc.yaml"), ":includes:\n  - "+filepath.Join(dir, "nope.yaml")+"\n")

	t.Run("missing config file", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer

		cmd := NewCmdBuild(fSys, &out)
		cmd.SetArgs([]string{filepath.Join(dir, "missing.yaml")})

		if err := cmd.Execute(); err == nil {
			t.Fatal("expected error for missing config file")
		}
	})

	t.Run("invalid config yaml", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer

		cmd := NewCmdBuild(fSys, &out)
		cmd.SetArgs([]string{badYAML})

		if err := cmd.Execute(); err == nil {
			t.Fatal("expected error for invalid config YAML")
		}
	})

	tests := []struct {
		name string
		opts Options
	}{
		{name: "missing pattern dir", opts: Options{Patterns: []string{filepath.Join(dir, "nope")}}},
		{name: "missing variables file", opts: Options{Variables: filepath.Join(dir, "nope.yaml")}},
		{name: "invalid variables yaml", opts: Options{Variables: badYAML}},
		{name: "non-list includes", opts: Options{Variables: nonListIncludes}},
		{name: "non-string include entry", opts: Options{Variables: nonStringInclude}},
		{name: "missing included file", opts: Options{Variables: missingInclude}},
		{name: "missing source file", opts: Options{Source: filepath.Join(dir, "nope.tmpl")}},
		{name: "invalid template syntax", opts: Options{Source: badSrc}},
		{name: "invalid output path", opts: Options{Source: validSrc, Output: filepath.Join(dir, "no-such-dir", "out.txt")}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer

			if err := Run(tc.opts, fSys, &out); err == nil {
				t.Fatalf("Run(%+v) succeeded, want error", tc.opts)
			}
		})
	}
}
