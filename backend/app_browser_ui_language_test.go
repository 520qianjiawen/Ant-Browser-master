package backend

import (
	"ant-chrome/backend/internal/config"
	"reflect"
	"testing"
)

func TestResolveProfileBrowserUILanguage(t *testing.T) {
	cfg := &config.Config{
		Browser: config.BrowserConfig{
			DefaultBrowserLanguage: "fingerprint",
		},
	}

	mode, lang := resolveProfileBrowserUILanguage(&BrowserProfile{}, cfg, []string{"--lang=ja-JP"})
	if mode != browserUILanguageModeSet || lang != "ja-JP" {
		t.Fatalf("follow fingerprint = (%q, %q), want (%q, %q)", mode, lang, browserUILanguageModeSet, "ja-JP")
	}

	mode, lang = resolveProfileBrowserUILanguage(&BrowserProfile{BrowserLanguage: "system"}, cfg, []string{"--lang=ja-JP"})
	if mode != browserUILanguageModeSystem || lang != "" {
		t.Fatalf("explicit system = (%q, %q), want (%q, %q)", mode, lang, browserUILanguageModeSystem, "")
	}

	mode, lang = resolveProfileBrowserUILanguage(&BrowserProfile{BrowserLanguage: "en_us"}, cfg, []string{"--lang=ja-JP"})
	if mode != browserUILanguageModeSet || lang != "en-US" {
		t.Fatalf("explicit locale = (%q, %q), want (%q, %q)", mode, lang, browserUILanguageModeSet, "en-US")
	}

	mode, lang = resolveProfileBrowserUILanguage(&BrowserProfile{}, &config.Config{}, []string{"--lang=ja-JP"})
	if mode != browserUILanguageModeNone || lang != "" {
		t.Fatalf("unset default = (%q, %q), want (%q, %q)", mode, lang, browserUILanguageModeNone, "")
	}
}

func TestApplyBrowserUILanguageArgsForOS(t *testing.T) {
	base := []string{"--user-data-dir=/tmp/u", "--lang=en-US", "--accept-lang=en-US,en"}

	if got := applyBrowserUILanguageArgsForOS(base, browserUILanguageModeSet, "zh-CN", "darwin"); !reflect.DeepEqual(got, base) {
		t.Fatalf("darwin modified args = %#v, want %#v", got, base)
	}

	wantWinSet := []string{"--user-data-dir=/tmp/u", "--accept-lang=en-US,en", "--lang=zh-CN"}
	if got := applyBrowserUILanguageArgsForOS(base, browserUILanguageModeSet, "zh-CN", "windows"); !reflect.DeepEqual(got, wantWinSet) {
		t.Fatalf("windows set args = %#v, want %#v", got, wantWinSet)
	}

	wantWinSys := []string{"--user-data-dir=/tmp/u", "--accept-lang=en-US,en"}
	if got := applyBrowserUILanguageArgsForOS(base, browserUILanguageModeSystem, "", "linux"); !reflect.DeepEqual(got, wantWinSys) {
		t.Fatalf("linux system args = %#v, want %#v", got, wantWinSys)
	}
}
