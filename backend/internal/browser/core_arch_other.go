//go:build !darwin

package browser

func validateCoreBinaryArchitecture(string) error {
	return nil
}

func clearCoreQuarantineAttribute(string) {}
