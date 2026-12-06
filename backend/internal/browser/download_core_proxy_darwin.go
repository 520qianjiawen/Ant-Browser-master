//go:build darwin

package browser

import (
	"fmt"
	"net"
	"os/exec"
	"strings"
)

// readSystemProxy 通过 scutil --proxy 读取 macOS 系统网络代理配置。
func readSystemProxy() (string, error) {
	out, err := exec.Command("scutil", "--proxy").Output()
	if err != nil {
		return "", err
	}
	return parseMacOSSystemProxyOutput(string(out))
}

func parseMacOSSystemProxyOutput(raw string) (string, error) {
	values := make(map[string]string)
	for _, line := range strings.Split(raw, "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if key != "" && val != "" {
			values[key] = val
		}
	}

	if values["HTTPSEnable"] == "1" {
		if host, port := values["HTTPSProxy"], values["HTTPSPort"]; host != "" && port != "" {
			return "http://" + net.JoinHostPort(host, port), nil
		}
	}
	if values["HTTPEnable"] == "1" {
		if host, port := values["HTTPProxy"], values["HTTPPort"]; host != "" && port != "" {
			return "http://" + net.JoinHostPort(host, port), nil
		}
	}
	if values["SOCKSEnable"] == "1" {
		if host, port := values["SOCKSProxy"], values["SOCKSPort"]; host != "" && port != "" {
			return "socks5://" + net.JoinHostPort(host, port), nil
		}
	}
	return "", fmt.Errorf("macOS 系统代理未启用")
}
