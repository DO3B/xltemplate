package version

import (
	"bytes"
	"testing"
)

func TestRun(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	if err := Run(&buf); err != nil {
		t.Fatalf("Run() returned unexpected error: %v", err)
	}

	want := Version + "\n"
	if buf.String() != want {
		t.Fatalf("Run() wrote %q, want %q", buf.String(), want)
	}
}

func TestNewCmdVersion(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	cmd := NewCmdVersion(&buf)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute() returned unexpected error: %v", err)
	}

	want := Version + "\n"
	if buf.String() != want {
		t.Fatalf("Execute() wrote %q, want %q", buf.String(), want)
	}
}
