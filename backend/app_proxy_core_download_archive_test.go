package backend

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestSanitizeProxyArchiveFileModeStripsSpecialBits(t *testing.T) {
	mode := sanitizeProxyArchiveFileMode(os.ModeSetuid | os.ModeSetgid | os.ModeSticky | 0o755)
	if mode&os.ModeSetuid != 0 || mode&os.ModeSetgid != 0 || mode&os.ModeSticky != 0 {
		t.Fatalf("special bits were not stripped: %v", mode)
	}
	if mode != 0o755 {
		t.Fatalf("got mode %o, want 0755", mode)
	}
}

func TestExtractZipArchiveRejectsTraversalAndSymlink(t *testing.T) {
	tmp := t.TempDir()

	// Traversal zip
	traversalPath := filepath.Join(tmp, "traversal.zip")
	if err := writeTestZip(traversalPath, func(w *zip.Writer) error {
		f, err := w.Create("../escape.txt")
		if err != nil {
			return err
		}
		_, err = f.Write([]byte("nope"))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := extractZipArchive(traversalPath, filepath.Join(tmp, "out1")); err == nil {
		t.Fatal("expected traversal zip to be rejected")
	}

	// Symlink zip
	symlinkPath := filepath.Join(tmp, "symlink.zip")
	if err := writeTestZip(symlinkPath, func(w *zip.Writer) error {
		hdr := &zip.FileHeader{Name: "link", Method: zip.Store}
		hdr.SetMode(os.ModeSymlink | 0o777)
		f, err := w.CreateHeader(hdr)
		if err != nil {
			return err
		}
		_, err = f.Write([]byte("/etc/passwd"))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := extractZipArchive(symlinkPath, filepath.Join(tmp, "out2")); err == nil {
		t.Fatal("expected symlink zip to be rejected")
	}
}

func TestExtractTarGzArchiveRejectsSymlinkAndHardlink(t *testing.T) {
	tmp := t.TempDir()
	for _, tc := range []struct {
		name     string
		typeflag byte
	}{
		{name: "symlink", typeflag: tar.TypeSymlink},
		{name: "hardlink", typeflag: tar.TypeLink},
	} {
		t.Run(tc.name, func(t *testing.T) {
			archivePath := filepath.Join(tmp, tc.name+".tar.gz")
			if err := writeTestTarGz(archivePath, &tar.Header{
				Name:     "bad-link",
				Typeflag: tc.typeflag,
				Linkname: "/etc/passwd",
				Mode:     0o777,
			}); err != nil {
				t.Fatal(err)
			}
			if err := extractTarGzArchive(archivePath, filepath.Join(tmp, "out-"+tc.name)); err == nil {
				t.Fatalf("expected %s tar.gz to be rejected", tc.name)
			}
		})
	}
}

func TestCopyWithSizeLimitEnforcesLimits(t *testing.T) {
	var dst bytes.Buffer
	if _, err := copyWithSizeLimit(&dst, bytes.NewReader([]byte("abcdef")), 5, 10, "big.bin"); err == nil {
		t.Fatal("expected single-file limit error")
	}
	dst.Reset()
	if _, err := copyWithSizeLimit(&dst, bytes.NewReader([]byte("abcdef")), 10, 5, "total.bin"); err == nil {
		t.Fatal("expected total size limit error")
	}
}

func writeTestZip(path string, fn func(*zip.Writer) error) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := zip.NewWriter(f)
	if err := fn(w); err != nil {
		_ = w.Close()
		return err
	}
	return w.Close()
}

func writeTestTarGz(path string, hdr *tar.Header) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(hdr); err != nil {
		_ = tw.Close()
		_ = gz.Close()
		return err
	}
	if err := tw.Close(); err != nil {
		_ = gz.Close()
		return err
	}
	return gz.Close()
}
