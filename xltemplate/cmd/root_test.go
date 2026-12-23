package cmd

import (
	"bytes"
	"do3b/xltemplate/cmd/version"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/filesys"
)

//nolint:paralleltest // Reads package-level Verbose flag via cobra PersistentFlags.
func TestNewRootCmd_Version(t *testing.T) {
	var out bytes.Buffer

	root := NewRootCmd(filesys.MakeFsOnDisk(), &out)
	root.SetArgs([]string{"version"})

	if err := root.Execute(); err != nil {
		t.Fatalf("Execute(version) failed: %v", err)
	}

	want := version.Version + "\n"
	if out.String() != want {
		t.Fatalf("output = %q, want %q", out.String(), want)
	}
}

//nolint:paralleltest // Mutates package-level Verbose flag and global slog log level.
func TestNewRootCmd_BuildVerbose(t *testing.T) {
	origVerbose := Verbose
	origLevel := slog.SetLogLoggerLevel(slog.LevelInfo)

	t.Cleanup(func() {
		Verbose = origVerbose

		slog.SetLogLoggerLevel(origLevel)
	})

	dir := t.TempDir()

	src := filepath.Join(dir, "demo.tmpl")
	if err := os.WriteFile(src, []byte("hello verbose"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer

	root := NewRootCmd(filesys.MakeFsOnDisk(), &out)
	root.SetArgs([]string{"-v", "build", "--source", src})

	if err := root.Execute(); err != nil {
		t.Fatalf("Execute(-v build) failed: %v", err)
	}

	if !Verbose {
		t.Fatal("expected Verbose flag to be true")
	}

	if out.String() != "hello verbose" {
		t.Fatalf("output = %q, want %q", out.String(), "hello verbose")
	}
}

//nolint:paralleltest // Uses package-level Verbose flag via cobra PersistentFlags.
func TestNewRootCmd_UnknownSubcommand(t *testing.T) {
	var out bytes.Buffer

	root := NewRootCmd(filesys.MakeFsOnDisk(), &out)
	root.SetArgs([]string{"does-not-exist"})
	root.SilenceErrors = true
	root.SilenceUsage = true

	if err := root.Execute(); err == nil {
		t.Fatal("expected error for unknown subcommand")
	}
}
