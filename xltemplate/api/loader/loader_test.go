package loader

import (
	"do3b/xltemplate/api/git"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/filesys"
)

func initLoaderTestRepo(t *testing.T) string {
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

	if err := os.MkdirAll(filepath.Join(repoDir, "lib"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(repoDir, "lib", "tpl.tmpl"), []byte("from-git"), 0o600); err != nil {
		t.Fatal(err)
	}

	runGit("add", ".")
	runGit("commit", "-m", "initial")

	slashed := filepath.ToSlash(repoDir)
	if strings.HasPrefix(slashed, "/") {
		return "file://" + slashed
	}

	return "file:///" + slashed
}

func TestIsRemoteFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		path string
		want bool
	}{
		{"http://example.com/file.yaml", true},
		{"https://example.com/file.yaml", true},
		{"file:///tmp/file.yaml", false},
		{"/local/file.yaml", false},
		{"relative/file.yaml", false},
		{"://bad-url", false},
	}

	for _, tc := range tests {
		if got := IsRemoteFile(tc.path); got != tc.want {
			t.Errorf("IsRemoteFile(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

const outsideFile = "/outside.txt"

func setupRestrictionFS(t *testing.T) (filesys.FileSystem, filesys.ConfirmedDir) {
	t.Helper()

	fSys := filesys.MakeFsInMemory()

	if err := fSys.MkdirAll("/root/sub"); err != nil {
		t.Fatal(err)
	}

	for path, content := range map[string]string{
		"/root/a.txt":     "a",
		"/root/sub/b.txt": "b",
		outsideFile:       "x",
	} {
		if err := fSys.WriteFile(path, []byte(content)); err != nil {
			t.Fatal(err)
		}
	}

	root, err := filesys.ConfirmDir(fSys, "/root")
	if err != nil {
		t.Fatal(err)
	}

	return fSys, root
}

func TestRestrictions(t *testing.T) {
	t.Parallel()

	fSys, root := setupRestrictionFS(t)

	tests := []struct {
		name    string
		fn      LoadRestrictorFunc
		path    string
		want    string
		wantErr bool
	}{
		{name: "RestrictionNone passes through", fn: RestrictionNone, path: outsideFile, want: outsideFile},
		{name: "RestrictionRootOnly allows file in root", fn: RestrictionRootOnly, path: "/root/a.txt", want: "/root/a.txt"},
		{name: "RestrictionRootOnly allows file in subdir", fn: RestrictionRootOnly, path: "/root/sub/b.txt", want: "/root/sub/b.txt"},
		{name: "RestrictionRootOnly rejects directory", fn: RestrictionRootOnly, path: "/root/sub", wantErr: true},
		{name: "RestrictionRootOnly rejects escaping file", fn: RestrictionRootOnly, path: outsideFile, wantErr: true},
		{name: "RestrictionRootOnly rejects missing file", fn: RestrictionRootOnly, path: "/root/missing.txt", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := tc.fn(fSys, root, tc.path)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q", tc.path)
				}

				return
			}

			if err != nil || got != tc.want {
				t.Fatalf("got (%q, %v), want (%q, nil)", got, err, tc.want)
			}
		})
	}
}

func TestNewLoader_Local(t *testing.T) {
	t.Parallel()

	fSys := filesys.MakeFsOnDisk()
	dir := t.TempDir()
	filePath := filepath.Join(dir, "demo.tmpl")

	if err := os.WriteFile(filePath, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("local file", func(t *testing.T) {
		t.Parallel()

		fl, err := NewLoader(RestrictionRootOnly, filePath, fSys)
		if err != nil {
			t.Fatalf("NewLoader failed: %v", err)
		}

		if fl.Repo() != "" {
			t.Fatalf("Repo() = %q, want empty string", fl.Repo())
		}

		if fl.FilePath != "demo.tmpl" {
			t.Fatalf("FilePath = %q, want %q", fl.FilePath, "demo.tmpl")
		}

		data, err := fl.Load(fl.FilePath)
		if err != nil {
			t.Fatalf("Load failed: %v", err)
		}

		if string(data) != "hello" {
			t.Fatalf("Load() = %q, want %q", string(data), "hello")
		}

		if err := fl.Cleanup(); err != nil {
			t.Fatalf("Cleanup failed: %v", err)
		}
	})

	t.Run("local directory", func(t *testing.T) {
		t.Parallel()

		fl, err := NewLoader(RestrictionRootOnly, dir, fSys)
		if err != nil {
			t.Fatalf("NewLoader failed: %v", err)
		}

		if fl.Root() != dir {
			t.Fatalf("Root() = %q, want %q", fl.Root(), dir)
		}
	})

	t.Run("missing path returns ErrRtNotDir", func(t *testing.T) {
		t.Parallel()

		_, err := NewLoader(RestrictionRootOnly, filepath.Join(dir, "missing"), fSys)
		if err == nil {
			t.Fatal("expected error for missing path")
		}

		if !strings.Contains(err.Error(), ErrRtNotDir.Error()) {
			t.Fatalf("error = %q, want substring %q", err.Error(), ErrRtNotDir.Error())
		}
	})
}

func TestNewLoader_LocalGitRepo(t *testing.T) {
	t.Parallel()

	repoURL := initLoaderTestRepo(t)
	fSys := filesys.MakeFsOnDisk()

	fl, err := NewLoader(RestrictionNone, repoURL+"//lib/tpl.tmpl", fSys)
	if err != nil {
		t.Fatalf("NewLoader(git) failed: %v", err)
	}

	t.Cleanup(func() { _ = fl.Cleanup() })

	if fl.Repo() == "" {
		t.Fatal("expected non-empty Repo() for git loader")
	}

	if fl.FilePath != "tpl.tmpl" {
		t.Fatalf("FilePath = %q, want %q", fl.FilePath, "tpl.tmpl")
	}

	data, err := fl.Load(fl.FilePath)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if string(data) != "from-git" {
		t.Fatalf("Load() = %q, want %q", string(data), "from-git")
	}
}

func TestFileLoader_NewAndCycles(t *testing.T) {
	t.Parallel()

	fSys := filesys.MakeFsInMemory()

	for _, d := range []string{"/root/sub", "/other", "/clone/nested"} {
		if err := fSys.MkdirAll(d); err != nil {
			t.Fatal(err)
		}
	}

	fl := NewLoaderOrDie(RestrictionRootOnly, fSys, "/root")

	for _, bad := range []string{"", "/other", "missing", "."} {
		if _, err := fl.New(bad); err == nil {
			t.Fatalf("expected error for fl.New(%q)", bad)
		}
	}

	sub, err := fl.New("sub")
	if err != nil {
		t.Fatalf("New(sub) failed: %v", err)
	}

	if _, err := sub.New(".."); err == nil {
		t.Fatal("expected cycle error for parent directory")
	}

	assertGitLoaderCycles(t, fSys)
}

func assertGitLoaderCycles(t *testing.T, fSys filesys.FileSystem) {
	t.Helper()

	cloneDir, err := filesys.ConfirmDir(fSys, "/clone")
	if err != nil {
		t.Fatal(err)
	}

	rs, err := git.NewRepoSpecFromURL("https://github.com/org/repo")
	if err != nil {
		t.Fatal(err)
	}

	gitLoader, err := newLoaderAtGitClone(rs, fSys, nil, git.DoNothingCloner(cloneDir))
	if err != nil {
		t.Fatalf("newLoaderAtGitClone failed: %v", err)
	}

	nested, err := gitLoader.New("nested")
	if err != nil {
		t.Fatalf("New(nested) failed: %v", err)
	}

	if _, err := nested.New("../../other"); err == nil {
		t.Fatal("expected git containment violation error")
	}

	if _, err := nested.New("https://github.com/org/repo"); err == nil {
		t.Fatal("expected git repo cycle error")
	}
}

func TestFileLoader_LoadHTTP(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.tmpl":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("remote content"))
		case "/missing.tmpl":
			w.WriteHeader(http.StatusNotFound)
		case "/org/repo":
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	fSys := filesys.MakeFsInMemory()
	if err := fSys.MkdirAll("/root"); err != nil {
		t.Fatal(err)
	}

	fl := NewLoaderOrDie(RestrictionRootOnly, fSys, "/root")
	fl.http = srv.Client()

	t.Run("200 OK", func(t *testing.T) {
		t.Parallel()

		data, err := fl.Load(srv.URL + "/ok.tmpl")
		if err != nil {
			t.Fatalf("Load HTTP failed: %v", err)
		}

		if string(data) != "remote content" {
			t.Fatalf("got %q, want %q", string(data), "remote content")
		}
	})

	t.Run("404 non-git URL returns ErrHTTP", func(t *testing.T) {
		t.Parallel()

		_, err := fl.Load(srv.URL + "/missing.tmpl")
		if !errors.Is(err, ErrHTTP) {
			t.Fatalf("error = %v, want ErrHTTP", err)
		}
	})

	t.Run("404 git-like URL reports git repository", func(t *testing.T) {
		t.Parallel()

		_, err := fl.Load(srv.URL + "/org/repo")
		if err == nil || !strings.Contains(err.Error(), "git repository") {
			t.Fatalf("error = %v, want git repository error", err)
		}
	})

	t.Run("connection error", func(t *testing.T) {
		t.Parallel()

		closedSrv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		closedURL := closedSrv.URL
		closedSrv.Close()

		if _, err := fl.Load(closedURL + "/ok.tmpl"); err == nil {
			t.Fatal("expected error against closed server")
		}
	})
}
