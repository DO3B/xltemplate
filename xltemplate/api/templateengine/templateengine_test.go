package templateengine

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type warnCaptureHandler struct {
	mu      sync.Mutex
	records []slog.Record
}

func (h *warnCaptureHandler) Enabled(_ context.Context, lvl slog.Level) bool {
	return lvl >= slog.LevelWarn
}

func (h *warnCaptureHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.records = append(h.records, r.Clone())

	return nil
}

func (h *warnCaptureHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *warnCaptureHandler) WithGroup(string) slog.Handler      { return h }

func TestParse_WithoutPatterns(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		patterns []string
	}{
		{name: "nil patterns", patterns: nil},
		{name: "empty patterns slice", patterns: []string{}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			te := NewTemplateEngine(
				"simple.tmpl",
				map[string]any{"name": "world"},
				`Hello {{ .name | upper }} ({{ .fallback | default "ok" }})!`,
				tc.patterns,
			)

			got, err := te.Parse()
			if err != nil {
				t.Fatalf("Parse() returned unexpected error: %v", err)
			}

			want := "Hello WORLD (ok)!"
			if got != want {
				t.Fatalf("Parse() = %q, want %q", got, want)
			}
		})
	}
}

func TestParse_RecursiveIncludesAndSprig(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	libPath := filepath.Join(dir, "library.tmpl")
	authorsPath := filepath.Join(dir, "authors.tmpl")

	if err := os.WriteFile(libPath, []byte(`{{define "library"}}{{- range .}}{{.title}}{{with .collection}} ({{.}}){{end}}: {{include "authors" .}}
{{end -}}{{end}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(authorsPath, []byte(`{{define "authors"}}{{.authors | join ", "}}{{end}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	vars := map[string]any{
		"books": []map[string]any{
			{"title": "Birth", "collection": "My Life", "authors": []string{"A. Mitchel", "F. Lu"}},
			{"title": "Io ucciso", "authors": []string{"G. Faletti"}},
		},
	}

	te := NewTemplateEngine("demo.tmpl", vars, `{{include "library" .books}}`, []string{libPath, authorsPath})

	got, err := te.Parse()
	if err != nil {
		t.Fatalf("Parse() returned unexpected error: %v", err)
	}

	want := "Birth (My Life): A. Mitchel, F. Lu\nIo ucciso: G. Faletti\n"
	if got != want {
		t.Fatalf("Parse() = %q, want %q", got, want)
	}
}

//nolint:paralleltest // Mutates the global slog.Default logger.
func TestParse_MissingVariableWarns(t *testing.T) {
	orig := slog.Default()

	t.Cleanup(func() { slog.SetDefault(orig) })

	h := &warnCaptureHandler{}
	slog.SetDefault(slog.New(h))

	te := NewTemplateEngine("missing.tmpl", map[string]any{}, "value={{.missing}}", nil)

	got, err := te.Parse()
	if err != nil {
		t.Fatalf("Parse() returned unexpected error: %v", err)
	}

	if got != "value=<no value>" {
		t.Fatalf("Parse() = %q, want %q", got, "value=<no value>")
	}

	if len(h.records) != 1 {
		t.Fatalf("got %d warning logs, want 1", len(h.records))
	}
}

func TestParse_Errors(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	badPattern := filepath.Join(dir, "bad.tmpl")

	if err := os.WriteFile(badPattern, []byte(`{{define "bad"}}{{.unclosed`), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		source   string
		vars     map[string]any
		patterns []string
		wantErr  string
	}{
		{
			name:    "invalid source syntax",
			source:  "{{if .x}}",
			wantErr: "failed to parse template",
		},
		{
			name:     "missing pattern file",
			source:   "hello",
			patterns: []string{filepath.Join(dir, "does-not-exist.tmpl")},
			wantErr:  "failed to parse pattern files",
		},
		{
			name:     "invalid pattern syntax",
			source:   "hello",
			patterns: []string{badPattern},
			wantErr:  "failed to parse pattern files",
		},
		{
			name:    "missing included template",
			source:  `{{include "nonexistent" .}}`,
			wantErr: "failed to execute template",
		},
		{
			name:    "execution error calling non-function",
			source:  `{{.notAFunc "arg"}}`,
			vars:    map[string]any{"notAFunc": "string-val"},
			wantErr: "failed to execute template",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			te := NewTemplateEngine("err.tmpl", tc.vars, tc.source, tc.patterns)

			_, err := te.Parse()
			if err == nil {
				t.Fatalf("Parse() succeeded, want error containing %q", tc.wantErr)
			}

			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Parse() error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}
