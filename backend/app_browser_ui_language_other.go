//go:build !darwin

package backend

func acquireMacBrowserUILanguageOverride(_, _, _ string) (func(), error) {
	return func() {}, nil
}
