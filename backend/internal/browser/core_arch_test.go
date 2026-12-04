//go:build darwin

package browser

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func buildStubMachOBinary(t *testing.T, goarch string) string {
	t.Helper()
	tmpDir := t.TempDir()
	srcPath := filepath.Join(tmpDir, "main.go")
	outPath := filepath.Join(tmpDir, "stub-"+goarch)
	if err := os.WriteFile(srcPath, []byte("package main\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatalf("write stub main.go failed: %v", err)
	}
	cmd := exec.Command("go", "build", "-o", outPath, srcPath)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=darwin", "GOARCH="+goarch)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build stub %s binary failed: %v (%s)", goarch, err, strings.TrimSpace(string(out)))
	}
	return outPath
}

func TestValidateCoreBinaryArchitectureForArch(t *testing.T) {
	arm64Bin := buildStubMachOBinary(t, "arm64")
	amd64Bin := buildStubMachOBinary(t, "amd64")

	if err := validateCoreBinaryArchitectureForArch(arm64Bin, "arm64"); err != nil {
		t.Fatalf("arm64 binary on arm64 should succeed: %v", err)
	}
	if err := validateCoreBinaryArchitectureForArch(amd64Bin, "amd64"); err != nil {
		t.Fatalf("amd64 binary on amd64 should succeed: %v", err)
	}
	if err := validateCoreBinaryArchitectureForArch(amd64Bin, "arm64"); err != nil {
		t.Fatalf("amd64 binary on arm64 (Rosetta 2) should succeed: %v", err)
	}
	err := validateCoreBinaryArchitectureForArch(arm64Bin, "amd64")
	if err == nil || !strings.Contains(err.Error(), "Intel Mac") {
		t.Fatalf("expected Intel Mac mismatch error for arm64 binary on amd64, got: %v", err)
	}

	// Non-Mach-O wrapper script should be tolerated.
	scriptPath := filepath.Join(t.TempDir(), "chrome")
	if err := os.WriteFile(scriptPath, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write script failed: %v", err)
	}
	if err := validateCoreBinaryArchitectureForArch(scriptPath, "amd64"); err != nil {
		t.Fatalf("script wrapper should not fail Mach-O check: %v", err)
	}
}
