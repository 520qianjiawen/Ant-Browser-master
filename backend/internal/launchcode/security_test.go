package launchcode

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAPIAuthMiddlewareProtectsCDPAndAPIsExceptHealth(t *testing.T) {
	server := NewLaunchServer(nil, nil, nil, 0)
	server.SetAPIAuthConfig(APIAuthConfig{
		Enabled: true,
		APIKey:  "test-secret-key",
		Header:  DefaultAPIKeyHeader,
	})
	handler := server.buildHandler(true)

	// /api/health remains exempt.
	healthReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:19876/api/health", nil)
	healthReq.RemoteAddr = "127.0.0.1:50000"
	healthResp := httptest.NewRecorder()
	handler.ServeHTTP(healthResp, healthReq)
	if healthResp.Code != http.StatusOK {
		t.Fatalf("GET /api/health status = %d, want %d", healthResp.Code, http.StatusOK)
	}

	// CDP root proxy requires API key when auth is active.
	cdpReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:19876/json/list", nil)
	cdpReq.RemoteAddr = "127.0.0.1:50001"
	cdpResp := httptest.NewRecorder()
	handler.ServeHTTP(cdpResp, cdpReq)
	if cdpResp.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /json/list status = %d, want %d", cdpResp.Code, http.StatusUnauthorized)
	}

	// CDP root proxy passes auth check with valid key (returns 503 with no active debug target).
	cdpAuthReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:19876/json/list", nil)
	cdpAuthReq.RemoteAddr = "127.0.0.1:50002"
	cdpAuthReq.Header.Set(DefaultAPIKeyHeader, "test-secret-key")
	cdpAuthResp := httptest.NewRecorder()
	handler.ServeHTTP(cdpAuthResp, cdpAuthReq)
	if cdpAuthResp.Code != http.StatusServiceUnavailable {
		t.Fatalf("authenticated GET /json/list status = %d, want %d", cdpAuthResp.Code, http.StatusServiceUnavailable)
	}

	// /api/* requires API key when auth is active.
	apiReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:19876/api/launch/tasks", nil)
	apiReq.RemoteAddr = "127.0.0.1:50003"
	apiResp := httptest.NewRecorder()
	handler.ServeHTTP(apiResp, apiReq)
	if apiResp.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /api/launch/tasks status = %d, want %d", apiResp.Code, http.StatusUnauthorized)
	}
}

func TestLocalhostMiddlewareValidatesHostAndOrigin(t *testing.T) {
	server := NewLaunchServer(nil, nil, nil, 0)
	handler := server.buildHandler(true)

	cases := []struct {
		name       string
		remoteAddr string
		host       string
		origin     string
		wantCode   int
	}{
		{name: "valid 127.0.0.1", remoteAddr: "127.0.0.1:1234", host: "127.0.0.1:19876", wantCode: http.StatusOK},
		{name: "valid localhost", remoteAddr: "127.0.0.1:1234", host: "localhost:19876", wantCode: http.StatusOK},
		{name: "valid ipv6 loopback", remoteAddr: "[::1]:1234", host: "[::1]:19876", wantCode: http.StatusOK},
		{name: "valid wails origin", remoteAddr: "127.0.0.1:1234", host: "127.0.0.1:19876", origin: "wails://wails", wantCode: http.StatusOK},
		{name: "valid loopback origin", remoteAddr: "127.0.0.1:1234", host: "127.0.0.1:19876", origin: "http://localhost:34115", wantCode: http.StatusOK},
		{name: "dns rebinding host rejected", remoteAddr: "127.0.0.1:1234", host: "attacker.example:19876", wantCode: http.StatusForbidden},
		{name: "cross-origin rejected", remoteAddr: "127.0.0.1:1234", host: "127.0.0.1:19876", origin: "https://evil.example", wantCode: http.StatusForbidden},
		{name: "non-loopback remote rejected", remoteAddr: "192.0.2.10:1234", host: "127.0.0.1:19876", wantCode: http.StatusForbidden},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:19876/api/health", nil)
			req.RemoteAddr = tc.remoteAddr
			req.Host = tc.host
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			resp := httptest.NewRecorder()
			handler.ServeHTTP(resp, req)
			if resp.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d (body=%s)", resp.Code, tc.wantCode, resp.Body.String())
			}
		})
	}
}
