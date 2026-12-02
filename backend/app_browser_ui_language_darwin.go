//go:build darwin

package backend

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

var macBundleLanguageLocks = struct {
	sync.Mutex
	byBundle map[string]*sync.Mutex
}{
	byBundle: make(map[string]*sync.Mutex),
}

func lockMacBundleLanguage(bundleID string) func() {
	macBundleLanguageLocks.Lock()
	mu := macBundleLanguageLocks.byBundle[bundleID]
	if mu == nil {
		mu = &sync.Mutex{}
		macBundleLanguageLocks.byBundle[bundleID] = mu
	}
	macBundleLanguageLocks.Unlock()
	mu.Lock()
	return mu.Unlock
}

func acquireMacBrowserUILanguageOverride(binaryPath, mode, concreteLang string) (func(), error) {
	noop := func() {}
	if mode == browserUILanguageModeNone {
		return noop, nil
	}
	if mode == browserUILanguageModeSet && strings.TrimSpace(concreteLang) == "" {
		return noop, nil
	}

	bundleID, err := readMacAppBundleIdentifier(binaryPath)
	if err != nil || bundleID == "" {
		return noop, err
	}

	unlock := lockMacBundleLanguage(bundleID)
	prevLangs, hadPrev, err := readMacAppAppleLanguages(bundleID)
	if err != nil {
		unlock()
		return noop, err
	}

	switch mode {
	case browserUILanguageModeSystem:
		if hadPrev {
			if delErr := deleteMacAppAppleLanguages(bundleID); delErr != nil {
				unlock()
				return noop, delErr
			}
		}
	case browserUILanguageModeSet:
		if err := writeMacAppAppleLanguages(bundleID, []string{strings.TrimSpace(concreteLang)}); err != nil {
			unlock()
			return noop, err
		}
	default:
		unlock()
		return noop, nil
	}

	var once sync.Once
	restore := func() {
		once.Do(func() {
			defer unlock()
			if hadPrev && len(prevLangs) > 0 {
				_ = writeMacAppAppleLanguages(bundleID, prevLangs)
				return
			}
			_ = deleteMacAppAppleLanguages(bundleID)
		})
	}
	return restore, nil
}

func readMacAppBundleIdentifier(binaryPath string) (string, error) {
	cleaned := filepath.Clean(strings.TrimSpace(binaryPath))
	if cleaned == "" || cleaned == "." {
		return "", nil
	}
	infoPlist := filepath.Clean(filepath.Join(filepath.Dir(cleaned), "..", "Info.plist"))
	if _, err := os.Stat(infoPlist); err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	out, err := exec.Command("/usr/libexec/PlistBuddy", "-c", "Print :CFBundleIdentifier", infoPlist).Output()
	if err != nil {
		return "", fmt.Errorf("读取 macOS 应用 BundleIdentifier 失败: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func readMacAppAppleLanguages(bundleID string) ([]string, bool, error) {
	exported, err := exec.Command("defaults", "export", bundleID, "-").Output()
	if err != nil {
		return nil, false, nil
	}
	cmd := exec.Command("plutil", "-extract", "AppleLanguages", "json", "-o", "-", "-")
	cmd.Stdin = bytes.NewReader(exported)
	out, err := cmd.Output()
	if err != nil {
		return nil, false, nil
	}
	var langs []string
	if err := json.Unmarshal(bytes.TrimSpace(out), &langs); err != nil {
		return nil, false, fmt.Errorf("解析 AppleLanguages 失败: %w", err)
	}
	if len(langs) == 0 {
		return nil, false, nil
	}
	return langs, true, nil
}

func writeMacAppAppleLanguages(bundleID string, langs []string) error {
	if len(langs) == 0 {
		return deleteMacAppAppleLanguages(bundleID)
	}
	args := append([]string{"write", bundleID, "AppleLanguages", "-array"}, langs...)
	out, err := exec.Command("defaults", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("写入 AppleLanguages 失败: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func deleteMacAppAppleLanguages(bundleID string) error {
	out, err := exec.Command("defaults", "delete", bundleID, "AppleLanguages").CombinedOutput()
	if err != nil {
		msg := strings.ToLower(string(out))
		if strings.Contains(msg, "does not exist") || strings.Contains(msg, "not found") {
			return nil
		}
		return fmt.Errorf("清理 AppleLanguages 失败: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}
