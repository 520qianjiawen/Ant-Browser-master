package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

type antClient struct {
	baseURL   string
	apiHeader string
	apiKey    string
	http      *http.Client
	msgID     atomic.Int64
}

func newAntClientFromEnv() *antClient {
	base := strings.TrimSpace(os.Getenv("ANT_CHROME_BASE_URL"))
	if base == "" {
		base = "http://127.0.0.1:19876"
	}
	base = strings.TrimRight(base, "/")

	header := strings.TrimSpace(os.Getenv("ANT_CHROME_API_HEADER"))
	if header == "" {
		header = "X-Ant-Api-Key"
	}

	return &antClient{
		baseURL:   base,
		apiHeader: header,
		apiKey:    strings.TrimSpace(os.Getenv("ANT_CHROME_API_KEY")),
		http:      &http.Client{Timeout: 65 * time.Second},
	}
}

func (c *antClient) request(method, path string, body interface{}) (map[string]interface{}, error) {
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(raw)
	}

	req, err := http.NewRequest(method, c.baseURL+path, bodyReader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.apiKey != "" {
		req.Header.Set(c.apiHeader, c.apiKey)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request %s %s failed (is Ant Browser running?): %w", method, path, err)
	}
	defer resp.Body.Close()

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}

	var parsed map[string]interface{}
	if len(bytes.TrimSpace(rawResp)) > 0 {
		if err := json.Unmarshal(rawResp, &parsed); err != nil {
			return nil, fmt.Errorf("HTTP %d invalid JSON: %s", resp.StatusCode, string(rawResp))
		}
	}
	if resp.StatusCode >= 400 {
		if errMsg, _ := parsed["error"].(string); errMsg != "" {
			return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, errMsg)
		}
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(rawResp))
	}
	if okVal, hasOK := parsed["ok"].(bool); hasOK && !okVal {
		if errMsg, _ := parsed["error"].(string); errMsg != "" {
			return nil, fmt.Errorf("%s", errMsg)
		}
	}
	return parsed, nil
}

type cdpTarget struct {
	ID                   string `json:"id"`
	Type                 string `json:"type"`
	Title                string `json:"title"`
	URL                  string `json:"url"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

func (c *antClient) resolveDebugBaseURL(args map[string]interface{}) (string, error) {
	if port := intArg(args, "debugPort"); port > 0 {
		return fmt.Sprintf("http://127.0.0.1:%d", port), nil
	}
	selector := buildSelector(args)
	if len(selector) > 0 {
		res, err := c.request(http.MethodPost, "/api/runtime/status", map[string]interface{}{
			"selector": selector,
		})
		if err != nil {
			return "", err
		}
		if direct, _ := res["directDebugUrl"].(string); strings.TrimSpace(direct) != "" {
			return strings.TrimRight(direct, "/"), nil
		}
		if port, ok := res["debugPort"].(float64); ok && int(port) > 0 {
			return fmt.Sprintf("http://127.0.0.1:%d", int(port)), nil
		}
		return "", fmt.Errorf("target instance is not debug-ready (running=%v, debugReady=%v)", res["running"], res["debugReady"])
	}

	res, err := c.request(http.MethodGet, "/api/runtime/active", nil)
	if err != nil {
		return "", err
	}
	if active, _ := res["active"].(bool); !active {
		return "", fmt.Errorf("no active Ant Browser instance; call launch_profile first")
	}
	if direct, _ := res["directDebugUrl"].(string); strings.TrimSpace(direct) != "" {
		return strings.TrimRight(direct, "/"), nil
	}
	if port, ok := res["debugPort"].(float64); ok && int(port) > 0 {
		return fmt.Sprintf("http://127.0.0.1:%d", int(port)), nil
	}
	if cdpURL, _ := res["cdpUrl"].(string); strings.TrimSpace(cdpURL) != "" {
		return strings.TrimRight(cdpURL, "/"), nil
	}
	return "", fmt.Errorf("active instance has no debugPort or cdpUrl")
}

func (c *antClient) listCDPTargets(debugBase string) ([]cdpTarget, error) {
	req, err := http.NewRequest(http.MethodGet, debugBase+"/json", nil)
	if err != nil {
		return nil, err
	}
	if c.apiKey != "" && strings.HasPrefix(debugBase, c.baseURL) {
		req.Header.Set(c.apiHeader, c.apiKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("CDP /json HTTP %d: %s", resp.StatusCode, string(b))
	}
	var targets []cdpTarget
	if err := json.NewDecoder(resp.Body).Decode(&targets); err != nil {
		return nil, err
	}
	return targets, nil
}

func (c *antClient) openCDPTarget(debugBase, targetURL string) (*cdpTarget, error) {
	endpoint := debugBase + "/json/new?" + url.QueryEscape(targetURL)
	req, err := http.NewRequest(http.MethodPut, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		// Some Chromium builds require GET /json/new?... if PUT is rejected
		req2, _ := http.NewRequest(http.MethodGet, endpoint, nil)
		resp2, err2 := c.http.Do(req2)
		if err2 != nil {
			return nil, err2
		}
		defer resp2.Body.Close()
		if resp2.StatusCode >= 400 {
			b, _ := io.ReadAll(io.LimitReader(resp2.Body, 4096))
			return nil, fmt.Errorf("CDP /json/new HTTP %d: %s", resp2.StatusCode, string(b))
		}
		var target cdpTarget
		if err := json.NewDecoder(resp2.Body).Decode(&target); err != nil {
			return nil, err
		}
		return &target, nil
	}
	var target cdpTarget
	if err := json.NewDecoder(resp.Body).Decode(&target); err != nil {
		return nil, err
	}
	return &target, nil
}

func (c *antClient) resolvePageTarget(args map[string]interface{}) (string, *cdpTarget, error) {
	debugBase, err := c.resolveDebugBaseURL(args)
	if err != nil {
		return "", nil, err
	}
	targets, err := c.listCDPTargets(debugBase)
	if err != nil {
		return "", nil, err
	}
	wantID := strArg(args, "targetId")
	for i := range targets {
		if wantID != "" {
			if targets[i].ID == wantID {
				return debugBase, &targets[i], nil
			}
			continue
		}
		if targets[i].Type == "page" && targets[i].WebSocketDebuggerURL != "" {
			return debugBase, &targets[i], nil
		}
	}
	if wantID != "" {
		return "", nil, fmt.Errorf("tab targetId %q not found", wantID)
	}
	return "", nil, fmt.Errorf("no open page tab found in browser")
}

func (c *antClient) cdpCall(wsURL, method string, params map[string]interface{}) (json.RawMessage, error) {
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	conn, _, err := dialer.Dial(wsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("connect CDP websocket %s: %w", wsURL, err)
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	id := c.msgID.Add(1)
	payload := map[string]interface{}{
		"id":     id,
		"method": method,
	}
	if params != nil {
		payload["params"] = params
	}
	if err := conn.WriteJSON(payload); err != nil {
		return nil, err
	}

	for {
		var reply struct {
			ID     int64           `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := conn.ReadJSON(&reply); err != nil {
			return nil, err
		}
		if reply.ID != id {
			continue
		}
		if reply.Error != nil {
			return nil, fmt.Errorf("CDP %s error (%d): %s", method, reply.Error.Code, reply.Error.Message)
		}
		return reply.Result, nil
	}
}

func (c *antClient) evalJS(wsURL, expression string) (interface{}, error) {
	raw, err := c.cdpCall(wsURL, "Runtime.evaluate", map[string]interface{}{
		"expression":    expression,
		"awaitPromise":  true,
		"returnByValue": true,
	})
	if err != nil {
		return nil, err
	}
	var res struct {
		Result struct {
			Type        string      `json:"type"`
			Value       interface{} `json:"value"`
			Description string      `json:"description"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception *struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	if res.ExceptionDetails != nil {
		msg := res.ExceptionDetails.Text
		if res.ExceptionDetails.Exception != nil && res.ExceptionDetails.Exception.Description != "" {
			msg = res.ExceptionDetails.Exception.Description
		}
		return nil, fmt.Errorf("JS exception: %s", msg)
	}
	if res.Result.Value == nil && res.Result.Description != "" {
		return res.Result.Description, nil
	}
	return res.Result.Value, nil
}
