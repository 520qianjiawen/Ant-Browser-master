package backend

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateGitRepoURL(t *testing.T) {
	valid := []string{
		"https://github.com/example/repo.git",
		"http://127.0.0.1:8080/org/repo.git",
		"  https://github.com/example/repo  ",
	}
	for _, raw := range valid {
		if _, err := validateGitRepoURL(raw); err != nil {
			t.Fatalf("expected valid repo URL %q, got error: %v", raw, err)
		}
	}

	invalid := []string{
		"",
		"--upload-pack=id",
		"-c core.sshCommand=id",
		"file:///etc/passwd",
		"ext::sh -c id",
		"ssh://git@github.com/example/repo.git",
		"https://github.com/example/repo.git\n--bad",
		"https://github.com/example/repo name.git",
		"https://",
	}
	for _, raw := range invalid {
		if _, err := validateGitRepoURL(raw); err == nil {
			t.Fatalf("expected error for invalid repo URL %q, got nil", raw)
		}
	}
}

func TestValidateGitRef(t *testing.T) {
	valid := []string{
		"",
		"main",
		"v1.8.11",
		"release/2026-12",
		"  feature/test_1  ",
	}
	for _, raw := range valid {
		if _, err := validateGitRef(raw); err != nil {
			t.Fatalf("expected valid ref %q, got error: %v", raw, err)
		}
	}

	invalid := []string{
		"--branch",
		"-b",
		"main\n--upload-pack=id",
		"feature branch",
	}
	for _, raw := range invalid {
		if _, err := validateGitRef(raw); err == nil {
			t.Fatalf("expected error for invalid ref %q, got nil", raw)
		}
	}
}

func TestCloneAutomationGitRepositoryRefs(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required for the local repository fixture")
	}
	fixture := t.TempDir()
	repo := filepath.Join(fixture, "repo")
	if err := os.Mkdir(repo, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(fixture, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_COUNT", "0")

	run := func(dir string, args ...string) string {
		t.Helper()
		output, err := runGitCommandOutput(dir, args...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(output))
	}
	commit := func(content string) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, "script.js"), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		run(repo, "add", "script.js")
		run(repo, "commit", "-m", content)
		return run(repo, "rev-parse", "HEAD")
	}

	run(repo, "init", "--initial-branch=main")
	run(repo, "config", "user.name", "Git Import Fixture")
	run(repo, "config", "user.email", "git-import@example.invalid")
	run(repo, "config", "commit.gpgsign", "false")
	oldSHA := commit("original script")
	tagSHA := commit("tagged script")
	run(repo, "tag", "-a", "v1.0.0", "-m", "Version 1")
	mainSHA := commit("default branch script")
	run(repo, "checkout", "-b", "feature/import")
	featureSHA := commit("feature branch script")
	run(repo, "checkout", "main")

	// Use the production URL validator but route the synthetic HTTPS name
	// to this temporary Git repository. file:// also exercises shallow clones.
	const remote = "https://git-import.example.invalid/repo"
	localPath := filepath.ToSlash(repo)
	if filepath.VolumeName(repo) != "" {
		localPath = "/" + localPath
	}
	local := (&url.URL{Scheme: "file", Path: localPath}).String()
	run(repo, "config", "--global", "url."+local+".insteadOf", remote)

	for _, tc := range []struct {
		name, ref, wantSHA, wantScript string
		shallow                        bool
	}{
		{"default branch", "", mainSHA, "default branch script", true},
		{"named branch", "feature/import", featureSHA, "feature branch script", true},
		{"annotated tag", "v1.0.0", tagSHA, "tagged script", true},
		{"older commit SHA", oldSHA, oldSHA, "original script", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, cleanup, err := cloneAutomationGitRepository(remote, tc.ref)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			if got := run(dir, "rev-parse", "HEAD"); got != tc.wantSHA {
				t.Fatalf("checkout HEAD = %s, want %s", got, tc.wantSHA)
			}
			shallow := run(dir, "rev-parse", "--is-shallow-repository") == "true"
			if shallow != tc.shallow {
				t.Fatalf("shallow repository = %t, want %t", shallow, tc.shallow)
			}
			if !tc.shallow && run(dir, "rev-parse", "--abbrev-ref", "HEAD") != "HEAD" {
				t.Fatal("commit checkout should detach HEAD")
			}
			script, err := os.ReadFile(filepath.Join(dir, "script.js"))
			if err != nil {
				t.Fatal(err)
			}
			if string(script) != tc.wantScript {
				t.Fatalf("checked out script = %q, want %q", script, tc.wantScript)
			}
		})
	}
}
