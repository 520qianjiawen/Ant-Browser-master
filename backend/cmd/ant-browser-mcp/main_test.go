package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMCPHandshakeAndToolsList(t *testing.T) {
	var out bytes.Buffer
	srv := &mcpServer{
		client: newAntClientFromEnv(),
		out:    &out,
	}

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
	}, "\n") + "\n"

	if err := srv.serve(strings.NewReader(input)); err != nil {
		t.Fatalf("serve returned error: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 responses (skipping notification), got %d: %s", len(lines), out.String())
	}

	var initResp rpcResponse
	if err := json.Unmarshal([]byte(lines[0]), &initResp); err != nil {
		t.Fatalf("unmarshal init response: %v", err)
	}
	if initResp.Error != nil {
		t.Fatalf("unexpected init error: %#v", initResp.Error)
	}

	var listResp struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &listResp); err != nil {
		t.Fatalf("unmarshal list response: %v", err)
	}
	if len(listResp.Result.Tools) < 10 {
		t.Fatalf("expected at least 10 tools, got %d", len(listResp.Result.Tools))
	}
}

func TestLaunchProfileHeadlessPayload(t *testing.T) {
	var gotBody map[string]interface{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/runtime/session" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"ok":         true,
			"debugReady": true,
			"cdpUrl":     "http://127.0.0.1:19876",
		})
	}))
	defer ts.Close()

	srv := &mcpServer{
		client: &antClient{baseURL: ts.URL, http: ts.Client()},
	}
	res := srv.callTool("launch_profile", map[string]interface{}{
		"code":      "ZK6O7D",
		"headless":  true,
		"startUrls": []interface{}{"https://example.com"},
	})
	if isErr, _ := res["isError"].(bool); isErr {
		t.Fatalf("unexpected tool error: %#v", res)
	}
	launchArgs, _ := gotBody["launchArgs"].([]interface{})
	if len(launchArgs) != 1 || launchArgs[0] != "--headless=new" {
		t.Fatalf("launchArgs = %#v, want [--headless=new]", launchArgs)
	}
}
