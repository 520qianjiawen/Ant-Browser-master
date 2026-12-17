package launchcode

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

func isLoopbackHostname(host string) bool {
	normalized := strings.ToLower(strings.TrimSpace(host))
	normalized = strings.TrimPrefix(normalized, "[")
	normalized = strings.TrimSuffix(normalized, "]")
	return normalized == "127.0.0.1" || normalized == "localhost" || normalized == "::1"
}

func extractHostWithoutPort(rawHost string) (string, bool) {
	trimmed := strings.TrimSpace(rawHost)
	if trimmed == "" {
		return "", false
	}
	if strings.HasPrefix(trimmed, "[") {
		if strings.HasSuffix(trimmed, "]") {
			return trimmed[1 : len(trimmed)-1], true
		}
		host, _, err := net.SplitHostPort(trimmed)
		if err != nil {
			return "", false
		}
		return host, true
	}
	if strings.Count(trimmed, ":") > 1 {
		// Bare IPv6 address such as "::1".
		return trimmed, true
	}
	if strings.Contains(trimmed, ":") {
		host, _, err := net.SplitHostPort(trimmed)
		if err != nil {
			return "", false
		}
		return host, true
	}
	return trimmed, true
}

func isAllowedHostHeader(rawHost string) bool {
	host, ok := extractHostWithoutPort(rawHost)
	if !ok {
		return false
	}
	return isLoopbackHostname(host)
}

func isAllowedOriginHeader(rawOrigin string) bool {
	trimmed := strings.TrimSpace(rawOrigin)
	if trimmed == "" {
		return true
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "wails", "app":
		return true
	case "http", "https":
		return isLoopbackHostname(u.Hostname())
	default:
		return false
	}
}

// localhostMiddleware 只允许本机回环地址访问，并校验 Host 与 Origin 防止 DNS 重绑定和跨站请求。
func (s *LaunchServer) localhostMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || !isLoopbackHostname(host) {
			writeJSON(w, http.StatusForbidden, map[string]interface{}{
				"ok":    false,
				"error": "forbidden: only localhost is allowed",
			})
			return
		}
		if !isAllowedHostHeader(r.Host) {
			writeJSON(w, http.StatusForbidden, map[string]interface{}{
				"ok":    false,
				"error": "forbidden: invalid host header",
			})
			return
		}
		if !isAllowedOriginHeader(r.Header.Get("Origin")) {
			writeJSON(w, http.StatusForbidden, map[string]interface{}{
				"ok":    false,
				"error": "forbidden: cross-origin request not allowed",
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// handleCDPProxy 将统一端口上的非 /api 请求转发到当前活动实例的 CDP 端口。
func (s *LaunchServer) handleCDPProxy(w http.ResponseWriter, r *http.Request) {
	debugPort, profileID, profileName := s.activeTarget()
	if debugPort <= 0 {
		writeJSON(w, http.StatusServiceUnavailable, map[string]interface{}{
			"ok":          false,
			"error":       "no active browser debug target",
			"profileId":   profileID,
			"profileName": profileName,
		})
		return
	}

	target, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", debugPort))
	if err != nil {
		http.Error(w, fmt.Sprintf("invalid cdp target: %v", err), http.StatusInternalServerError)
		return
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, proxyErr error) {
		http.Error(w, fmt.Sprintf("cdp proxy error: %v", proxyErr), http.StatusBadGateway)
	}
	proxy.ServeHTTP(w, r)
}

// writeJSON 写入 JSON 响应
func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func normalizeStringSlice(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		v := strings.TrimSpace(item)
		if v != "" {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeLaunchRequestParams(params LaunchRequestParams) LaunchRequestParams {
	params.LaunchArgs = normalizeStringSlice(params.LaunchArgs)
	params.StartURLs = normalizeStringSlice(params.StartURLs)
	params.ProxyId = strings.TrimSpace(params.ProxyId)
	params.ProxyConfig = strings.TrimSpace(params.ProxyConfig)
	return params
}

func remoteIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return host
}
