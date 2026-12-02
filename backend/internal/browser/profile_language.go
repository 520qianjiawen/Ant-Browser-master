package browser

import "strings"

const (
	BrowserLanguageFollow      = ""
	BrowserLanguageSystem      = "system"
	BrowserLanguageFingerprint = "fingerprint"
)

// NormalizeBrowserLanguageMode 规范化实例级浏览器界面语言配置。
func NormalizeBrowserLanguageMode(value string) string {
	trimmed := strings.TrimSpace(value)
	switch strings.ToLower(trimmed) {
	case "", "follow", "default", "inherit":
		return BrowserLanguageFollow
	case "system", "os":
		return BrowserLanguageSystem
	case "fingerprint", "auto", "proxy":
		return BrowserLanguageFingerprint
	default:
		return normalizeBCP47Locale(trimmed)
	}
}

// NormalizeDefaultBrowserLanguage 规范化全局默认浏览器界面语言配置。
func NormalizeDefaultBrowserLanguage(value string) string {
	normalized := NormalizeBrowserLanguageMode(value)
	if normalized == BrowserLanguageSystem {
		return BrowserLanguageFollow
	}
	return normalized
}

func normalizeBCP47Locale(raw string) string {
	cleaned := strings.ReplaceAll(strings.TrimSpace(raw), "_", "-")
	parts := strings.Split(cleaned, "-")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		switch {
		case len(out) == 0:
			out = append(out, strings.ToLower(part))
		case len(part) == 2:
			out = append(out, strings.ToUpper(part))
		case len(part) == 4:
			out = append(out, strings.ToUpper(part[:1])+strings.ToLower(part[1:]))
		default:
			out = append(out, part)
		}
	}
	return strings.Join(out, "-")
}
