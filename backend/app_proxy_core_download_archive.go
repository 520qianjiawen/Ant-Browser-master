package backend

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	proxyCoreMaxArchiveEntries    = 4096
	proxyCoreMaxSingleFileBytes   = int64(256 << 20) // 256 MiB
	proxyCoreMaxUncompressedBytes = int64(512 << 20) // 512 MiB
)

func sanitizeProxyArchiveFileMode(mode os.FileMode) os.FileMode {
	return (mode & 0o777) | 0o644
}

func resolveSafeArchiveDest(targetDir string, name string) (string, error) {
	cleanTarget := filepath.Clean(targetDir)
	cleanName := filepath.Clean(filepath.FromSlash(name))
	if cleanName == "." || cleanName == ".." || strings.HasPrefix(cleanName, ".."+string(os.PathSeparator)) || filepath.IsAbs(cleanName) {
		return "", fmt.Errorf("压缩包包含非法路径: %s", name)
	}
	dest := filepath.Join(cleanTarget, cleanName)
	cleanDest := filepath.Clean(dest)
	if !strings.HasPrefix(cleanDest, cleanTarget+string(os.PathSeparator)) {
		return "", fmt.Errorf("压缩包包含非法路径: %s", name)
	}
	return cleanDest, nil
}

func copyWithSizeLimit(dst io.Writer, src io.Reader, maxSingle int64, remainingTotal int64, entryName string) (int64, error) {
	limit := maxSingle
	if remainingTotal < limit {
		limit = remainingTotal
	}
	if limit < 0 {
		return 0, fmt.Errorf("压缩包解压后总大小超过限制")
	}
	written, err := io.Copy(dst, io.LimitReader(src, limit+1))
	if err != nil {
		return written, err
	}
	if written > maxSingle {
		return written, fmt.Errorf("压缩包文件过大(%s): 超过单文件限制 %d 字节", entryName, maxSingle)
	}
	if written > remainingTotal {
		return written, fmt.Errorf("压缩包解压后总大小超过限制")
	}
	return written, nil
}

func extractProxyCoreArchive(archivePath string, targetDir string, binaryBase string, targetOS string) error {
	lower := strings.ToLower(archivePath)
	if strings.HasSuffix(lower, ".zip") {
		return extractZipArchive(archivePath, targetDir)
	}
	if strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz") {
		return extractTarGzArchive(archivePath, targetDir)
	}
	if strings.HasSuffix(lower, ".gz") {
		return extractGzipBinary(archivePath, filepath.Join(targetDir, proxyCoreBinaryName(binaryBase, targetOS)))
	}
	return fmt.Errorf("不支持的压缩格式: %s", filepath.Base(archivePath))
}

func extractGzipBinary(archivePath string, targetPath string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gz.Close()
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = copyWithSizeLimit(out, gz, proxyCoreMaxSingleFileBytes, proxyCoreMaxUncompressedBytes, filepath.Base(archivePath))
	return err
}

func extractZipArchive(archivePath string, targetDir string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer reader.Close()
	var totalWritten int64
	entryCount := 0
	for _, file := range reader.File {
		entryCount++
		if entryCount > proxyCoreMaxArchiveEntries {
			return fmt.Errorf("压缩包条目数量超过限制: %d > %d", entryCount, proxyCoreMaxArchiveEntries)
		}
		mode := file.FileInfo().Mode()
		if mode&os.ModeSymlink != 0 {
			return fmt.Errorf("压缩包不允许包含符号链接: %s", file.Name)
		}
		if mode != 0 && !mode.IsRegular() && !mode.IsDir() {
			return fmt.Errorf("压缩包不允许包含特殊文件类型: %s", file.Name)
		}
		written, err := writeArchiveFileWithLimit(
			targetDir,
			file.Name,
			mode,
			file.FileInfo().IsDir(),
			proxyCoreMaxSingleFileBytes,
			proxyCoreMaxUncompressedBytes-totalWritten,
			func() (io.ReadCloser, error) { return file.Open() },
		)
		if err != nil {
			return err
		}
		totalWritten += written
	}
	return nil
}

func extractTarGzArchive(archivePath string, targetDir string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var totalWritten int64
	entryCount := 0
	for {
		header, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		entryCount++
		if entryCount > proxyCoreMaxArchiveEntries {
			return fmt.Errorf("压缩包条目数量超过限制: %d > %d", entryCount, proxyCoreMaxArchiveEntries)
		}
		var isDir bool
		switch header.Typeflag {
		case tar.TypeDir:
			isDir = true
		case tar.TypeReg, tar.TypeRegA:
			isDir = false
		case tar.TypeSymlink, tar.TypeLink:
			return fmt.Errorf("压缩包不允许包含符号链接或硬链接: %s", header.Name)
		default:
			return fmt.Errorf("压缩包不允许包含特殊文件类型(%c): %s", header.Typeflag, header.Name)
		}
		written, err := writeArchiveFileWithLimit(
			targetDir,
			header.Name,
			os.FileMode(header.Mode),
			isDir,
			proxyCoreMaxSingleFileBytes,
			proxyCoreMaxUncompressedBytes-totalWritten,
			func() (io.ReadCloser, error) { return io.NopCloser(tr), nil },
		)
		if err != nil {
			return err
		}
		totalWritten += written
	}
}

func writeArchiveFileWithLimit(
	targetDir string,
	name string,
	mode os.FileMode,
	isDir bool,
	maxSingle int64,
	remainingTotal int64,
	open func() (io.ReadCloser, error),
) (int64, error) {
	dest, err := resolveSafeArchiveDest(targetDir, name)
	if err != nil {
		return 0, err
	}
	if isDir {
		return 0, os.MkdirAll(dest, 0o755)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return 0, err
	}
	src, err := open()
	if err != nil {
		return 0, err
	}
	defer src.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, sanitizeProxyArchiveFileMode(mode))
	if err != nil {
		return 0, err
	}
	written, copyErr := copyWithSizeLimit(out, src, maxSingle, remainingTotal, name)
	closeErr := out.Close()
	if copyErr != nil {
		return written, copyErr
	}
	if closeErr != nil {
		return written, closeErr
	}
	return written, nil
}

func findProxyCoreBinary(root string, binaryBase string, targetOS string) (string, error) {
	names := []string{proxyCoreBinaryName(binaryBase, targetOS), binaryBase}
	var matches []string
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		base := strings.ToLower(filepath.Base(path))
		for _, name := range names {
			if proxyCoreBinaryNameMatches(base, strings.ToLower(name), binaryBase, targetOS) {
				matches = append(matches, path)
				break
			}
		}
		return nil
	})
	if len(matches) == 0 {
		return "", fmt.Errorf("解压后未找到 %s 可执行文件", binaryBase)
	}
	sort.Strings(matches)
	return matches[0], nil
}

func proxyCoreBinaryNameMatches(base string, expected string, binaryBase string, targetOS string) bool {
	if base == expected {
		return true
	}
	baseNoExt := strings.TrimSuffix(base, ".exe")
	expectedNoExt := strings.TrimSuffix(expected, ".exe")
	if baseNoExt == expectedNoExt {
		return true
	}
	if binaryBase == "mihomo" && strings.HasPrefix(baseNoExt, "mihomo-") {
		return targetOS != "windows" || strings.HasSuffix(base, ".exe")
	}
	return false
}

func normalizeInstalledProxyCoreBinary(binaryPath string, installDir string, binaryBase string, targetOS string) (string, error) {
	standardPath := filepath.Join(installDir, proxyCoreBinaryName(binaryBase, targetOS))
	if sameCleanPath(binaryPath, standardPath) {
		return binaryPath, nil
	}
	if err := os.MkdirAll(filepath.Dir(standardPath), 0o755); err != nil {
		return "", err
	}
	if _, err := os.Stat(standardPath); err == nil {
		if err := os.Remove(standardPath); err != nil {
			return "", err
		}
	}
	if err := os.Rename(binaryPath, standardPath); err != nil {
		return "", err
	}
	return standardPath, nil
}

func replaceDirContents(srcDir string, dstDir string) error {
	entries, err := os.ReadDir(dstDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "proxy-core-") || strings.HasPrefix(entry.Name(), "extract-") {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dstDir, entry.Name())); err != nil {
			return err
		}
	}
	return filepath.WalkDir(srcDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil || rel == "." {
			return err
		}
		dest := filepath.Join(dstDir, rel)
		if entry.IsDir() {
			return os.MkdirAll(dest, 0o755)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		return copyFile(path, dest, info.Mode())
	})
}

func copyFile(src string, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, sanitizeProxyArchiveFileMode(mode))
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
