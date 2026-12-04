//go:build darwin

package browser

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func extractDMGArchive(archivePath, dest string, progressCb func(int, string)) error {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}

	mountDir, err := os.MkdirTemp("", "ant-core-dmg-mount-*")
	if err != nil {
		return fmt.Errorf("创建 DMG 挂载目录失败: %w", err)
	}
	defer func() { _ = os.RemoveAll(mountDir) }()

	if progressCb != nil {
		progressCb(15, "正在挂载 DMG 镜像...")
	}

	attachCmd := exec.Command("hdiutil", "attach", "-nobrowse", "-readonly", "-noverify", "-mountpoint", mountDir, archivePath)
	if out, err := attachCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("挂载 DMG 失败: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	defer func() {
		_ = exec.Command("hdiutil", "detach", mountDir, "-force", "-quiet").Run()
	}()

	entries, err := os.ReadDir(mountDir)
	if err != nil {
		return fmt.Errorf("读取 DMG 内容失败: %w", err)
	}

	var chosenApp string
	for _, preferred := range []string{"Chromium.app", "Google Chrome.app", "SunBrowser.app"} {
		for _, entry := range entries {
			if entry.IsDir() && strings.EqualFold(entry.Name(), preferred) {
				chosenApp = entry.Name()
				break
			}
		}
		if chosenApp != "" {
			break
		}
	}
	if chosenApp == "" {
		for _, entry := range entries {
			if entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".app") {
				chosenApp = entry.Name()
				break
			}
		}
	}
	if chosenApp == "" {
		return fmt.Errorf("DMG 镜像中未找到 .app 浏览器程序")
	}

	if progressCb != nil {
		progressCb(55, fmt.Sprintf("正在提取 %s...", chosenApp))
	}

	srcApp := filepath.Join(mountDir, chosenApp)
	dstApp := filepath.Join(dest, chosenApp)
	if copyOut, err := exec.Command("ditto", srcApp, dstApp).CombinedOutput(); err != nil {
		return fmt.Errorf("复制 %s 失败: %v (%s)", chosenApp, err, strings.TrimSpace(string(copyOut)))
	}

	clearCoreQuarantineAttribute(dstApp)
	if progressCb != nil {
		progressCb(100, "解压完成！")
	}
	return nil
}
