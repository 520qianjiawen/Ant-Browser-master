package backend

import "testing"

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
