package backend

import (
	"ant-chrome/backend/internal/browser"
	"ant-chrome/backend/internal/config"
	"runtime"
	"strings"
)

const (
	browserUILanguageModeNone   = ""
	browserUILanguageModeSystem = "system"
	browserUILanguageModeSet    = "set"
)

func resolveProfileBrowserLanguageSetting(profile *BrowserProfile, cfg *config.Config) string {
	if profile != nil {
		if mode := browser.NormalizeBrowserLanguageMode(profile.BrowserLanguage); mode != browser.BrowserLanguageFollow {
			return mode
		}
	}
	if cfg != nil {
		return browser.NormalizeDefaultBrowserLanguage(cfg.Browser.DefaultBrowserLanguage)
	}
	return browser.BrowserLanguageFollow
}

func resolveProfileBrowserUILanguage(profile *BrowserProfile, cfg *config.Config, launchArgs []string) (string, string) {
	setting := resolveProfileBrowserLanguageSetting(profile, cfg)
	switch setting {
	case browser.BrowserLanguageFollow:
		return browserUILanguageModeNone, ""
	case browser.BrowserLanguageSystem:
		return browserUILanguageModeSystem, ""
	case browser.BrowserLanguageFingerprint:
		lang := strings.TrimSpace(browserArgValue(launchArgs, browserLangArg))
		if lang == "" {
			return browserUILanguageModeNone, ""
		}
		return browserUILanguageModeSet, browser.NormalizeBrowserLanguageMode(lang)
	default:
		return browserUILanguageModeSet, setting
	}
}

func applyBrowserUILanguageArgs(args []string, mode string, concreteLang string) []string {
	return applyBrowserUILanguageArgsForOS(args, mode, concreteLang, runtime.GOOS)
}

func applyBrowserUILanguageArgsForOS(args []string, mode string, concreteLang string, goos string) []string {
	// macOS Chromium/SunBrowser reads Cocoa AppleLanguages at startup and ignores
	// --lang for native menu localization, so keep --lang untouched on darwin.
	if strings.EqualFold(strings.TrimSpace(goos), "darwin") {
		return args
	}

	switch mode {
	case browserUILanguageModeSystem:
		return stripLaunchArgByKey(args, browserLangArg)
	case browserUILanguageModeSet:
		lang := strings.TrimSpace(concreteLang)
		if lang == "" {
			return args
		}
		filtered := stripLaunchArgByKey(args, browserLangArg)
		return append(filtered, browserLangArg+"="+lang)
	default:
		return args
	}
}

func stripLaunchArgByKey(args []string, targetKey string) []string {
	if len(args) == 0 {
		return args
	}
	normalizedTarget := strings.ToLower(strings.TrimSpace(targetKey))
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		trimmed := strings.TrimSpace(args[i])
		key, _, inline := strings.Cut(trimmed, "=")
		if strings.EqualFold(strings.TrimSpace(key), normalizedTarget) {
			if !inline && i+1 < len(args) && !strings.HasPrefix(strings.TrimSpace(args[i+1]), "--") {
				i++
			}
			continue
		}
		out = append(out, args[i])
	}
	return out
}
