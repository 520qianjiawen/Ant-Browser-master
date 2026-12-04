//go:build !darwin

package browser

import "fmt"

func extractDMGArchive(string, string, func(int, string)) error {
	return fmt.Errorf("当前操作系统不支持解压 .dmg 镜像")
}
