//go:build darwin

package browser

import (
	"debug/macho"
	"fmt"
	"os/exec"
	goruntime "runtime"
	"strings"
)

func validateCoreBinaryArchitecture(exePath string) error {
	return validateCoreBinaryArchitectureForArch(exePath, goruntime.GOARCH)
}

func validateCoreBinaryArchitectureForArch(exePath, targetArch string) error {
	cpus, ok := readMachOCPUArchitectures(exePath)
	if !ok || len(cpus) == 0 {
		return nil
	}

	hasArm64 := false
	hasAmd64 := false
	names := make([]string, 0, len(cpus))
	for _, cpu := range cpus {
		switch cpu {
		case macho.CpuArm64:
			hasArm64 = true
			names = append(names, "arm64")
		case macho.CpuAmd64:
			hasAmd64 = true
			names = append(names, "x86_64")
		default:
			names = append(names, cpu.String())
		}
	}

	switch targetArch {
	case "amd64":
		if hasAmd64 {
			return nil
		}
		return fmt.Errorf("内核架构不匹配：当前设备为 Intel Mac (x86_64/amd64)，该内核仅包含 %s 架构", strings.Join(names, ", "))
	case "arm64":
		if hasArm64 || hasAmd64 {
			return nil
		}
		return fmt.Errorf("内核架构不匹配：当前设备为 Apple Silicon (arm64)，该内核仅包含 %s 架构", strings.Join(names, ", "))
	default:
		return nil
	}
}

func readMachOCPUArchitectures(exePath string) ([]macho.Cpu, bool) {
	if fat, err := macho.OpenFat(exePath); err == nil {
		defer fat.Close()
		cpus := make([]macho.Cpu, 0, len(fat.Arches))
		for _, arch := range fat.Arches {
			cpus = append(cpus, arch.Cpu)
		}
		return cpus, true
	}

	if file, err := macho.Open(exePath); err == nil {
		defer file.Close()
		return []macho.Cpu{file.Cpu}, true
	}

	return nil, false
}

func clearCoreQuarantineAttribute(targetDir string) {
	if strings.TrimSpace(targetDir) == "" {
		return
	}
	_ = exec.Command("xattr", "-dr", "com.apple.quarantine", targetDir).Run()
}
