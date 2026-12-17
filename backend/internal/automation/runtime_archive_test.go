package automation

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestSanitizeRuntimeArchiveFileModeStripsSpecialBits(t *testing.T) {
	mode := sanitizeRuntimeArchiveFileMode(os.ModeSetuid | os.ModeSetgid | os.ModeSticky | 0o755)
	if mode != 0o755 {
		t.Fatalf("got mode %v, want 0755", mode)
	}
	if mode := sanitizeRuntimeArchiveFileMode(0); mode != 0o644 {
		t.Fatalf("got zero mode %v, want 0644", mode)
	}
}

func TestExtractZipRejectsSymlink(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "symlink.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	hdr := &zip.FileHeader{Name: "node_modules/evil", Method: zip.Store}
	hdr.SetMode(os.ModeSymlink | 0o777)
	entry, err := w.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("/etc/passwd")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	if err := extractZip(zipPath, filepath.Join(tmp, "out"), ""); err == nil {
		t.Fatal("expected symlink zip to be rejected")
	}
}

func TestExtractTarReaderRejectsSymlinkAndHardlink(t *testing.T) {
	for _, typeflag := range []byte{tar.TypeSymlink, tar.TypeLink} {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		if err := tw.WriteHeader(&tar.Header{
			Name:     "bad-entry",
			Typeflag: typeflag,
			Linkname: "/etc/passwd",
			Mode:     0o777,
		}); err != nil {
			t.Fatal(err)
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := extractTarReader(tar.NewReader(&buf), t.TempDir(), ""); err == nil {
			t.Fatalf("expected typeflag %c to be rejected", typeflag)
		}
	}
}

func TestCopyRuntimeArchiveFileWithLimitEnforcesLimits(t *testing.T) {
	var dst bytes.Buffer
	if _, err := copyRuntimeArchiveFileWithLimit(&dst, bytes.NewReader([]byte("abcdef")), 5, 10, "big.bin"); err == nil {
		t.Fatal("expected single-file limit error")
	}
	dst.Reset()
	if _, err := copyRuntimeArchiveFileWithLimit(&dst, bytes.NewReader([]byte("abcdef")), 10, 5, "total.bin"); err == nil {
		t.Fatal("expected total size limit error")
	}
}
