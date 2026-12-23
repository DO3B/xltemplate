package git

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/kustomize/kyaml/filesys"
)

const (
	testGitHubHost = "https://github.com/"
	testOrgRepo    = "org/repo"
)

type repoSpecTestCase struct {
	name           string
	raw            string
	wantHost       string
	wantRepoPath   string
	wantKustRoot   string
	wantRef        string
	wantTimeout    time.Duration
	wantSubmodules bool
}

var validRepoSpecCases = []repoSpecTestCase{
	{
		name:           "https github with double slash and ref",
		raw:            "https://github.com/org/repo//path/to/dir?ref=main",
		wantHost:       testGitHubHost,
		wantRepoPath:   testOrgRepo,
		wantKustRoot:   "path/to/dir",
		wantRef:        "main",
		wantTimeout:    defaultTimeout,
		wantSubmodules: defaultSubmodules,
	},
	{
		name:           "https github with triple slash and file path",
		raw:            "https://github.com/DO3B/xltemplate///sample/demo.tmpl?ref=feature/test",
		wantHost:       testGitHubHost,
		wantRepoPath:   "DO3B/xltemplate",
		wantKustRoot:   "sample/demo.tmpl",
		wantRef:        "feature/test",
		wantTimeout:    defaultTimeout,
		wantSubmodules: defaultSubmodules,
	},
	{
		name:           "version query param",
		raw:            "https://github.com/org/repo//sub?version=v1.2.3",
		wantHost:       testGitHubHost,
		wantRepoPath:   testOrgRepo,
		wantKustRoot:   "sub",
		wantRef:        "v1.2.3",
		wantTimeout:    defaultTimeout,
		wantSubmodules: defaultSubmodules,
	},
	{
		name:           "ref takes precedence over version",
		raw:            "https://github.com/org/repo//sub?version=v1.0.0&ref=v2.0.0",
		wantHost:       testGitHubHost,
		wantRepoPath:   testOrgRepo,
		wantKustRoot:   "sub",
		wantRef:        "v2.0.0",
		wantTimeout:    defaultTimeout,
		wantSubmodules: defaultSubmodules,
	},
	{
		name:           "timeout integer seconds and submodules false",
		raw:            "https://github.com/org/repo?timeout=45&submodules=false",
		wantHost:       testGitHubHost,
		wantRepoPath:   testOrgRepo,
		wantTimeout:    45 * time.Second,
		wantSubmodules: false,
	},
	{
		name:           "timeout duration string and submodules true",
		raw:            "https://github.com/org/repo?timeout=2m&submodules=true",
		wantHost:       testGitHubHost,
		wantRepoPath:   testOrgRepo,
		wantTimeout:    2 * time.Minute,
		wantSubmodules: true,
	},
	{
		name:           "invalid query params keep defaults",
		raw:            "https://github.com/org/repo?timeout=bad&submodules=maybe",
		wantHost:       testGitHubHost,
		wantRepoPath:   testOrgRepo,
		wantTimeout:    defaultTimeout,
		wantSubmodules: defaultSubmodules,
	},
	{
		name:           "scp style github url",
		raw:            "git@github.com:org/repo.git",
		wantHost:       "git@github.com:",
		wantRepoPath:   "org/repo.git",
		wantTimeout:    defaultTimeout,
		wantSubmodules: defaultSubmodules,
	},
	{
		name:           "ssh scheme github url normalized",
		raw:            "ssh://git@github.com/org/repo.git/sub/dir",
		wantHost:       "git@github.com:",
		wantRepoPath:   "org/repo.git",
		wantKustRoot:   "sub/dir",
		wantTimeout:    defaultTimeout,
		wantSubmodules: defaultSubmodules,
	},
	{
		name:           "scp style non-github host",
		raw:            "user@example.com:group/repo.git/templates",
		wantHost:       "user@example.com:",
		wantRepoPath:   "group/repo.git",
		wantKustRoot:   "templates",
		wantTimeout:    defaultTimeout,
		wantSubmodules: defaultSubmodules,
	},
	{
		name:           "azure devops _git delimiter",
		raw:            "https://user@dev.azure.com/org/project/_git/repo/path/to/tpl",
		wantHost:       "https://user@dev.azure.com/",
		wantRepoPath:   "org/project/_git/repo",
		wantKustRoot:   "path/to/tpl",
		wantTimeout:    defaultTimeout,
		wantSubmodules: defaultSubmodules,
	},
	{
		name:           "git suffix split",
		raw:            "https://gitlab.com/group/sub/repo.git/dir/file.tmpl",
		wantHost:       "https://gitlab.com/",
		wantRepoPath:   "group/sub/repo.git",
		wantKustRoot:   "dir/file.tmpl",
		wantTimeout:    defaultTimeout,
		wantSubmodules: defaultSubmodules,
	},
	{
		name:           "http url",
		raw:            "http://example.com/org/repo//dir",
		wantHost:       "http://example.com/",
		wantRepoPath:   testOrgRepo,
		wantKustRoot:   "dir",
		wantTimeout:    defaultTimeout,
		wantSubmodules: defaultSubmodules,
	},
	{
		name:           "file scheme url with subpath",
		raw:            "file:///tmp/myrepo//lib",
		wantHost:       "file://",
		wantRepoPath:   "/tmp/myrepo",
		wantKustRoot:   "lib",
		wantTimeout:    defaultTimeout,
		wantSubmodules: defaultSubmodules,
	},
	{
		name:           "file scheme url without subpath",
		raw:            "file:///tmp/myrepo",
		wantHost:       "file://",
		wantRepoPath:   "/tmp/myrepo",
		wantTimeout:    defaultTimeout,
		wantSubmodules: defaultSubmodules,
	},
	{
		name:           "git:: prefix is stripped",
		raw:            "git::https://github.com/org/repo//dir",
		wantHost:       testGitHubHost,
		wantRepoPath:   testOrgRepo,
		wantKustRoot:   "dir",
		wantTimeout:    defaultTimeout,
		wantSubmodules: defaultSubmodules,
	},
	{
		name:           "bare github host without scheme",
		raw:            "github.com/org/repo//dir",
		wantHost:       testGitHubHost,
		wantRepoPath:   testOrgRepo,
		wantKustRoot:   "dir",
		wantTimeout:    defaultTimeout,
		wantSubmodules: defaultSubmodules,
	},
	{
		name:           "malformed query returns defaults",
		raw:            "https://github.com/org/repo?%zz",
		wantHost:       testGitHubHost,
		wantRepoPath:   testOrgRepo,
		wantTimeout:    defaultTimeout,
		wantSubmodules: defaultSubmodules,
	},
}

func TestNewRepoSpecFromURL_Valid(t *testing.T) {
	t.Parallel()

	for _, tc := range validRepoSpecCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rs, err := NewRepoSpecFromURL(tc.raw)
			if err != nil {
				t.Fatalf("NewRepoSpecFromURL(%q) returned unexpected error: %v", tc.raw, err)
			}

			if rs.Host != tc.wantHost {
				t.Errorf("Host = %q, want %q", rs.Host, tc.wantHost)
			}

			if rs.RepoPath != tc.wantRepoPath {
				t.Errorf("RepoPath = %q, want %q", rs.RepoPath, tc.wantRepoPath)
			}

			if rs.KustRootPath != tc.wantKustRoot {
				t.Errorf("KustRootPath = %q, want %q", rs.KustRootPath, tc.wantKustRoot)
			}

			if rs.Ref != tc.wantRef {
				t.Errorf("Ref = %q, want %q", rs.Ref, tc.wantRef)
			}

			if rs.Timeout != tc.wantTimeout {
				t.Errorf("Timeout = %v, want %v", rs.Timeout, tc.wantTimeout)
			}

			if rs.Submodules != tc.wantSubmodules {
				t.Errorf("Submodules = %v, want %v", rs.Submodules, tc.wantSubmodules)
			}

			if rs.Raw() != tc.raw {
				t.Errorf("Raw() = %q, want %q", rs.Raw(), tc.raw)
			}

			if rs.CloneSpec() != tc.wantHost+tc.wantRepoPath {
				t.Errorf("CloneSpec() = %q, want %q", rs.CloneSpec(), tc.wantHost+tc.wantRepoPath)
			}
		})
	}
}

func TestNewRepoSpecFromURL_Invalid(t *testing.T) {
	t.Parallel()

	absPath := filepath.Join(t.TempDir(), "file.tmpl")

	tests := []struct {
		name string
		raw  string
	}{
		{name: "absolute path", raw: absPath},
		{name: "relative path", raw: "path/to/local/file.tmpl"},
		{name: "missing scheme", raw: "example.com/org/repo"},
		{name: "empty host", raw: "https://"},
		{name: "single path segment", raw: "https://github.com/onlyone"},
		{name: "path exits repo", raw: "https://github.com/org/repo//../escape"},
		{name: "empty url", raw: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if rs, err := NewRepoSpecFromURL(tc.raw); err == nil {
				t.Fatalf("NewRepoSpecFromURL(%q) = %+v, want error", tc.raw, rs)
			}
		})
	}
}

func TestRepoSpecAccessorsAndCleaner(t *testing.T) {
	t.Parallel()

	fSys := filesys.MakeFsInMemory()
	if err := fSys.MkdirAll("/clone/sub"); err != nil {
		t.Fatal(err)
	}

	cloneDir, err := filesys.ConfirmDir(fSys, "/clone")
	if err != nil {
		t.Fatal(err)
	}

	rs, err := NewRepoSpecFromURL("https://github.com/org/repo//sub")
	if err != nil {
		t.Fatal(err)
	}

	cloner := DoNothingCloner(cloneDir)
	if err := cloner(rs); err != nil {
		t.Fatalf("DoNothingCloner returned error: %v", err)
	}

	if rs.CloneDir() != cloneDir {
		t.Fatalf("CloneDir() = %q, want %q", rs.CloneDir(), cloneDir)
	}

	if !strings.HasSuffix(rs.AbsPath(), filepath.Join("clone", "sub")) {
		t.Fatalf("AbsPath() = %q, expected suffix %q", rs.AbsPath(), filepath.Join("clone", "sub"))
	}

	if err := rs.Cleaner(fSys)(); err != nil {
		t.Fatalf("Cleaner returned error: %v", err)
	}

	if fSys.Exists("/clone") {
		t.Fatal("expected /clone directory to be removed by Cleaner")
	}
}
