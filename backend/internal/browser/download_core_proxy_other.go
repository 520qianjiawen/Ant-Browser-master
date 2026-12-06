//go:build !windows && !darwin

package browser

import "fmt"

// readSystemProxy 非 Windows/macOS 平台不支持系统代理配置读取，直接回退环境变量。
func readSystemProxy() (string, error) {
	return "", fmt.Errorf("当前平台不支持系统代理配置读取")
}
