package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/filesys"
)

func initTestRepo(t *testing.T) (repoDir, fileURL string) {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}

	repoDir = t.TempDir()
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

	if err := os.WriteFile(filepath.Join(repoDir, "hello.tmpl"), []byte("v1"), 0o600); err != nil {
		t.Fatal(err)
	}

	runGit("add", "hello.tmpl")
	runGit("commit", "-m", "v1")
	runGit("tag", "v1.0.0")

	if err := os.WriteFile(filepath.Join(repoDir, "hello.tmpl"), []byte("v2"), 0o600); err != nil {
		t.Fatal(err)
	}

	runGit("add", "hello.tmpl")
	runGit("commit", "-m", "v2")

	slashed := filepath.ToSlash(repoDir)
	if strings.HasPrefix(slashed, "/") {
		fileURL = "file://" + slashed
	} else {
		fileURL = "file:///" + slashed
	}

	return repoDir, fileURL
}

func TestClonerUsingGitExec(t *testing.T) {
	t.Parallel()

	_, repoURL := initTestRepo(t)
	fSys := filesys.MakeFsOnDisk()

	t.Run("clone HEAD", func(t *testing.T) {
		t.Parallel()

		rs, err := NewRepoSpecFromURL(repoURL)
		if err != nil {
			t.Fatal(err)
		}

		if err := ClonerUsingGitExec(rs); err != nil {
			t.Fatalf("ClonerUsingGitExec failed: %v", err)
		}

		t.Cleanup(func() { _ = rs.Cleaner(fSys)() })

		data, err := os.ReadFile(filepath.Join(rs.CloneDir().String(), "hello.tmpl"))
		if err != nil {
			t.Fatal(err)
		}

		if string(data) != "v2" {
			t.Fatalf("hello.tmpl = %q, want %q", string(data), "v2")
		}
	})

	t.Run("clone tag ref", func(t *testing.T) {
		t.Parallel()

		rs, err := NewRepoSpecFromURL(repoURL + "?ref=v1.0.0")
		if err != nil {
			t.Fatal(err)
		}

		if err := ClonerUsingGitExec(rs); err != nil {
			t.Fatalf("ClonerUsingGitExec failed: %v", err)
		}

		t.Cleanup(func() { _ = rs.Cleaner(fSys)() })

		data, err := os.ReadFile(filepath.Join(rs.CloneDir().String(), "hello.tmpl"))
		if err != nil {
			t.Fatal(err)
		}

		if string(data) != "v1" {
			t.Fatalf("hello.tmpl = %q, want %q", string(data), "v1")
		}
	})

	t.Run("non-existent ref fails", func(t *testing.T) {
		t.Parallel()

		rs, err := NewRepoSpecFromURL(repoURL + "?ref=does-not-exist")
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = rs.Cleaner(fSys)() })

		if err := ClonerUsingGitExec(rs); err == nil {
			t.Fatal("expected error cloning non-existent ref")
		}
	})
}
