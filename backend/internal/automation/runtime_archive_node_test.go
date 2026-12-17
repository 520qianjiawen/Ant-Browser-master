package automation

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/ulikunitz/xz"
)

func TestExtractNodeDistributionSkipsUnusedOfficialToolLinks(t *testing.T) {
	const prefix = "node-v22.15.1-fixture/"
	const binary = "node binary fixture"
	for _, format := range []string{"tar.gz", "tar.xz"} {
		t.Run(format, func(t *testing.T) {
			archive := filepath.Join(t.TempDir(), "node."+format)
			out, err := os.Create(archive)
			if err != nil {
				t.Fatal(err)
			}
			defer out.Close()
			var compressed io.WriteCloser
			if format == "tar.gz" {
				compressed = gzip.NewWriter(out)
			} else {
				compressed, err = xz.NewWriter(out)
				if err != nil {
					t.Fatal(err)
				}
			}
			writer := tar.NewWriter(compressed)
			for name, target := range map[string]string{
				"bin/npm":      "../lib/node_modules/npm/bin/npm-cli.js",
				"bin/npx":      "../lib/node_modules/npm/bin/npx-cli.js",
				"bin/corepack": "../lib/node_modules/corepack/dist/corepack.js",
			} {
				if err := writer.WriteHeader(&tar.Header{
					Name: prefix + name, Typeflag: tar.TypeSymlink, Linkname: target,
					Mode: 0o777,
				}); err != nil {
					t.Fatal(err)
				}
			}
			if err := writer.WriteHeader(&tar.Header{
				Name: prefix + "bin/node", Typeflag: tar.TypeReg,
				Mode: 0o755, Size: int64(len(binary)),
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(writer, binary); err != nil {
				t.Fatal(err)
			}
			for _, closer := range []io.Closer{writer, compressed, out} {
				if err := closer.Close(); err != nil {
					t.Fatal(err)
				}
			}

			dest := t.TempDir()
			if err := extractNodeDistribution(archive, dest, format, prefix); err != nil {
				t.Fatal(err)
			}
			assertNodeExtraction(t, dest)
			content, err := os.ReadFile(filepath.Join(dest, "bin", "node"))
			if err != nil || string(content) != binary {
				t.Fatalf("node executable was not extracted intact: %v", err)
			}
			if err := extractArchive(archive, t.TempDir(), format, prefix); err == nil {
				t.Fatal("generic extraction unexpectedly accepted the Node symlink entries")
			}
		})
	}
}

func assertNodeExtraction(t *testing.T, dest string) {
	t.Helper()
	info, err := os.Lstat(filepath.Join(dest, "bin", "node"))
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("node executable is not a regular file: %v", info.Mode())
	}
	for _, name := range []string{"npm", "npx", "corepack"} {
		if _, err := os.Lstat(filepath.Join(dest, "bin", name)); !os.IsNotExist(err) {
			t.Fatalf("unused tool %s was written (lstat error: %v)", name, err)
		}
	}
}
