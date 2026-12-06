package browser

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVerifyCoreArchiveMD5(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "archive.zip")
	data := []byte("test-data-for-archive-md5")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}

	h := md5.New()
	h.Write(data)
	expected := hex.EncodeToString(h.Sum(nil))

	match, actual, err := verifyCoreArchiveMD5(p, expected)
	if err != nil || !match || actual != expected {
		t.Fatalf("verifyCoreArchiveMD5 failed: match=%v, actual=%s, err=%v", match, actual, err)
	}

	match, _, err = verifyCoreArchiveMD5(p, "wrong-hash")
	if err != nil || match {
		t.Fatalf("expected mismatch, got match=%v, err=%v", match, err)
	}
}

func TestDoConcurrentDownload_FailsOnWorkerHTTPError(t *testing.T) {
	prevDelay := coreDownloadChunkRetryDelay
	coreDownloadChunkRetryDelay = 5 * time.Millisecond
	defer func() { coreDownloadChunkRetryDelay = prevDelay }()

	payload := []byte(strings.Repeat("0123456789abcdef", 64)) // 1024 bytes
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rng := r.Header.Get("Range")
		if rng == "bytes=0-0" {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-0/%d", len(payload)))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[:1])
			return
		}
		if strings.HasPrefix(rng, "bytes=0-") {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-127/%d", len(payload)))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[:128])
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	tempFile, err := os.CreateTemp(t.TempDir(), "concurrent-fail-*.bin")
	if err != nil {
		t.Fatal(err)
	}
	defer tempFile.Close()

	err = doConcurrentDownload(context.Background(), srv.Client(), srv.URL, tempFile, func(string, int, string) {})
	if err == nil {
		t.Fatalf("expected error when worker chunks fail with HTTP 503, got nil")
	}
}

func TestExtractZipArchiveAndStripRoot_PreservesSymlinks(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "sunbrowser.zip")
	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)

	binHeader := &zip.FileHeader{Name: "SunBrowser.app/Contents/MacOS/SunBrowser", Method: zip.Deflate}
	binHeader.SetMode(0o755)
	bw, err := zw.CreateHeader(binHeader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bw.Write([]byte("binary")); err != nil {
		t.Fatal(err)
	}

	targetHeader := &zip.FileHeader{Name: "SunBrowser.app/Contents/Frameworks/Test.framework/Versions/A/Test", Method: zip.Deflate}
	targetHeader.SetMode(0) // 模拟无 Unix 权限位的 ZIP 条目，应回退为可读权限
	tw, err := zw.CreateHeader(targetHeader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("framework-bin")); err != nil {
		t.Fatal(err)
	}

	curHeader := &zip.FileHeader{Name: "SunBrowser.app/Contents/Frameworks/Test.framework/Versions/Current", Method: zip.Deflate}
	curHeader.SetMode(os.ModeSymlink | 0o777)
	cw, err := zw.CreateHeader(curHeader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cw.Write([]byte("A")); err != nil {
		t.Fatal(err)
	}

	symHeader := &zip.FileHeader{Name: "SunBrowser.app/Contents/Frameworks/Test.framework/Test", Method: zip.Deflate}
	symHeader.SetMode(os.ModeSymlink | 0o777)
	sw, err := zw.CreateHeader(symHeader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sw.Write([]byte("Versions/Current/Test")); err != nil {
		t.Fatal(err)
	}

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zf.Close(); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(dir, "out")
	if err := extractZipArchiveAndStripRoot(zipPath, dest, func(int, string) {}); err != nil {
		t.Fatalf("extractZipArchiveAndStripRoot failed: %v", err)
	}

	curPath := filepath.Join(dest, "SunBrowser.app/Contents/Frameworks/Test.framework/Versions/Current")
	curLink, err := os.Readlink(curPath)
	if err != nil || curLink != "A" {
		t.Fatalf("expected Versions/Current symlink -> A, got %q, err=%v", curLink, err)
	}

	resolvedData, err := os.ReadFile(filepath.Join(dest, "SunBrowser.app/Contents/Frameworks/Test.framework/Test"))
	if err != nil || string(resolvedData) != "framework-bin" {
		t.Fatalf("expected symlinked framework file content, got %q, err=%v", string(resolvedData), err)
	}
}

func TestExtractTarArchiveAndStripRoot_StripsRootWithPAXHeader(t *testing.T) {
	dir := t.TempDir()
	tarPath := filepath.Join(dir, "bundle.tar.gz")
	tf, err := os.Create(tarPath)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(tf)
	tw := tar.NewWriter(gw)

	if err := tw.WriteHeader(&tar.Header{
		Name:     "pax_global_header",
		Typeflag: tar.TypeXGlobalHeader,
		PAXRecords: map[string]string{
			"comment": "deadbeef",
		},
	}); err != nil {
		t.Fatal(err)
	}
	content := []byte("chrome-exec")
	if err := tw.WriteHeader(&tar.Header{
		Name:     "chrome-wrapper/chrome",
		Mode:     0o755,
		Size:     int64(len(content)),
		Typeflag: tar.TypeReg,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := tf.Close(); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(dir, "out")
	if err := extractTarArchiveAndStripRoot(tarPath, dest, func(int, string) {}); err != nil {
		t.Fatalf("extractTarArchiveAndStripRoot failed: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dest, "chrome"))
	if err != nil || string(got) != "chrome-exec" {
		t.Fatalf("expected top-level wrapper stripped so dest/chrome exists, got %q, err=%v", string(got), err)
	}
}
