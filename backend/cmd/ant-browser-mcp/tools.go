package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func toolDefinitions() []map[string]interface{} {
	selectorProps := map[string]interface{}{
		"code":        map[string]interface{}{"type": "string", "description": "6-char launch code (e.g. ZK6O7D)"},
		"profileId":   map[string]interface{}{"type": "string", "description": "Profile UUID"},
		"profileName": map[string]interface{}{"type": "string", "description": "Exact profile name"},
		"debugPort":   map[string]interface{}{"type": "integer", "description": "Optional direct CDP debug port"},
		"targetId":    map[string]interface{}{"type": "string", "description": "Optional CDP page targetId"},
	}

	return []map[string]interface{}{
		{
			"name":        "health",
			"description": "Check whether Ant Browser LaunchServer is running and reachable.",
			"inputSchema": map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
		},
		{
			"name":        "list_profiles",
			"description": "List all Ant Browser profiles with launchCode, coreId, proxyId, browserLanguage, and running status.",
			"inputSchema": map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
		},
		{
			"name":        "create_profile",
			"description": "Create a new Ant Browser profile.",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"profileName":     map[string]interface{}{"type": "string", "description": "Profile display name"},
					"coreId":          map[string]interface{}{"type": "string", "description": "Optional browser core ID"},
					"proxyId":         map[string]interface{}{"type": "string", "description": "Optional proxy ID from proxy pool (e.g. __direct__)"},
					"proxyConfig":     map[string]interface{}{"type": "string", "description": "Optional inline proxy URI (e.g. hysteria2://... or http://...)"},
					"browserLanguage": map[string]interface{}{"type": "string", "description": "Optional UI language: '', 'system', 'fingerprint', 'en-US', 'zh-CN', etc."},
					"fingerprintArgs": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"launchArgs":      map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"tags":            map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"launchCode":      map[string]interface{}{"type": "string", "description": "Optional custom launch code"},
				},
				"required": []string{"profileName"},
			},
		},
		{
			"name":        "launch_profile",
			"description": "Launch an Ant Browser profile and wait until its CDP debugging endpoint is ready. Set headless=true to pass --headless=new (supported by standard Chromium cores; SunBrowser requires headed mode).",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"code":                 map[string]interface{}{"type": "string", "description": "Launch code (e.g. ZK6O7D)"},
					"profileId":            map[string]interface{}{"type": "string", "description": "Profile UUID"},
					"profileName":          map[string]interface{}{"type": "string", "description": "Profile name"},
					"keywords":             map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"tags":                 map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"headless":             map[string]interface{}{"type": "boolean", "description": "Pass --headless=new when launching (Chromium cores)"},
					"startUrls":            map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"skipDefaultStartUrls": map[string]interface{}{"type": "boolean"},
					"launchArgs":           map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"timeoutMs":            map[string]interface{}{"type": "integer", "description": "Wait timeout in ms (default 30000)"},
				},
			},
		},
		{
			"name":        "stop_profile",
			"description": "Stop a running Ant Browser profile.",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"code":        map[string]interface{}{"type": "string"},
					"profileId":   map[string]interface{}{"type": "string"},
					"profileName": map[string]interface{}{"type": "string"},
				},
			},
		},
		{
			"name":        "runtime_active",
			"description": "Get the currently active Ant Browser runtime target and CDP URLs.",
			"inputSchema": map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
		},
		{
			"name":        "list_tabs",
			"description": "List open page tabs for the active or specified Ant Browser instance.",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"code":        selectorProps["code"],
					"profileId":   selectorProps["profileId"],
					"profileName": selectorProps["profileName"],
					"debugPort":   selectorProps["debugPort"],
				},
			},
		},
		{
			"name":        "open_url",
			"description": "Navigate the current tab (or a new tab when newTab=true) to a URL and wait for page load.",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"url":         map[string]interface{}{"type": "string", "description": "Target URL to open"},
					"newTab":      map[string]interface{}{"type": "boolean", "description": "Open in a new tab instead of navigating current tab"},
					"code":        selectorProps["code"],
					"profileId":   selectorProps["profileId"],
					"profileName": selectorProps["profileName"],
					"debugPort":   selectorProps["debugPort"],
					"targetId":    selectorProps["targetId"],
				},
				"required": []string{"url"},
			},
		},
		{
			"name":        "get_page_content",
			"description": "Read the current page title, URL, and text (or HTML) content, optionally scoped by CSS selector.",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"selector":    map[string]interface{}{"type": "string", "description": "Optional CSS selector to scope extraction"},
					"format":      map[string]interface{}{"type": "string", "enum": []string{"text", "html"}, "description": "Extraction format (default text)"},
					"maxChars":    map[string]interface{}{"type": "integer", "description": "Maximum characters to return (default 12000)"},
					"code":        selectorProps["code"],
					"profileId":   selectorProps["profileId"],
					"profileName": selectorProps["profileName"],
					"debugPort":   selectorProps["debugPort"],
					"targetId":    selectorProps["targetId"],
				},
			},
		},
		{
			"name":        "click",
			"description": "Scroll an element matching a CSS selector into view and click it.",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"selector":    map[string]interface{}{"type": "string", "description": "CSS selector of element to click"},
					"code":        selectorProps["code"],
					"profileId":   selectorProps["profileId"],
					"profileName": selectorProps["profileName"],
					"debugPort":   selectorProps["debugPort"],
					"targetId":    selectorProps["targetId"],
				},
				"required": []string{"selector"},
			},
		},
		{
			"name":        "type_text",
			"description": "Focus an input/textarea matching a CSS selector and type text into it.",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"selector":    map[string]interface{}{"type": "string", "description": "CSS selector of input/textarea"},
					"text":        map[string]interface{}{"type": "string", "description": "Text to type"},
					"clear":       map[string]interface{}{"type": "boolean", "description": "Clear existing value first (default true)"},
					"pressEnter":  map[string]interface{}{"type": "boolean", "description": "Dispatch Enter key after typing"},
					"code":        selectorProps["code"],
					"profileId":   selectorProps["profileId"],
					"profileName": selectorProps["profileName"],
					"debugPort":   selectorProps["debugPort"],
					"targetId":    selectorProps["targetId"],
				},
				"required": []string{"selector", "text"},
			},
		},
		{
			"name":        "evaluate_js",
			"description": "Evaluate a JavaScript expression (supports Promises) in the page context and return its JSON value.",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"expression":  map[string]interface{}{"type": "string", "description": "JavaScript expression to evaluate"},
					"code":        selectorProps["code"],
					"profileId":   selectorProps["profileId"],
					"profileName": selectorProps["profileName"],
					"debugPort":   selectorProps["debugPort"],
					"targetId":    selectorProps["targetId"],
				},
				"required": []string{"expression"},
			},
		},
		{
			"name":        "screenshot",
			"description": "Capture a PNG screenshot of the browser tab, save it to disk, and return both the image and path.",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"fullPage":    map[string]interface{}{"type": "boolean", "description": "Capture full scrollable page"},
					"savePath":    map[string]interface{}{"type": "string", "description": "Optional output PNG path (defaults to temp file)"},
					"code":        selectorProps["code"],
					"profileId":   selectorProps["profileId"],
					"profileName": selectorProps["profileName"],
					"debugPort":   selectorProps["debugPort"],
					"targetId":    selectorProps["targetId"],
				},
			},
		},
		{
			"name":        "list_automation_scripts",
			"description": "List saved Playwright automation scripts configured inside Ant Browser.",
			"inputSchema": map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
		},
		{
			"name":        "run_automation_script",
			"description": "Run a saved Ant Browser Playwright automation script by scriptId.",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"scriptId":          map[string]interface{}{"type": "string"},
					"code":              map[string]interface{}{"type": "string", "description": "Optional target launch code override"},
					"profileId":         map[string]interface{}{"type": "string", "description": "Optional target profileId override"},
					"params":            map[string]interface{}{"type": "object", "description": "Optional params JSON object override"},
					"useScriptSelector": map[string]interface{}{"type": "boolean"},
					"useScriptParams":   map[string]interface{}{"type": "boolean"},
				},
				"required": []string{"scriptId"},
			},
		},
	}
}

func (s *mcpServer) callTool(name string, args map[string]interface{}) map[string]interface{} {
	if args == nil {
		args = map[string]interface{}{}
	}
	switch name {
	case "health":
		res, err := s.client.request(http.MethodGet, "/api/health", nil)
		if err != nil {
			return errorResult(err)
		}
		return jsonResult(res)
	case "list_profiles":
		res, err := s.client.request(http.MethodGet, "/api/profiles", nil)
		if err != nil {
			return errorResult(err)
		}
		return jsonResult(res)
	case "create_profile":
		return s.toolCreateProfile(args)
	case "launch_profile":
		return s.toolLaunchProfile(args)
	case "stop_profile":
		return s.toolStopProfile(args)
	case "runtime_active":
		res, err := s.client.request(http.MethodGet, "/api/runtime/active", nil)
		if err != nil {
			return errorResult(err)
		}
		return jsonResult(res)
	case "list_tabs":
		return s.toolListTabs(args)
	case "open_url":
		return s.toolOpenURL(args)
	case "get_page_content":
		return s.toolGetPageContent(args)
	case "click":
		return s.toolClick(args)
	case "type_text":
		return s.toolTypeText(args)
	case "evaluate_js":
		return s.toolEvaluateJS(args)
	case "screenshot":
		return s.toolScreenshot(args)
	case "list_automation_scripts":
		res, err := s.client.request(http.MethodGet, "/api/automation/scripts", nil)
		if err != nil {
			return errorResult(err)
		}
		return jsonResult(res)
	case "run_automation_script":
		return s.toolRunAutomationScript(args)
	default:
		return errorResult(fmt.Errorf("unknown tool: %s", name))
	}
}

func (s *mcpServer) toolCreateProfile(args map[string]interface{}) map[string]interface{} {
	profileName := strArg(args, "profileName")
	if profileName == "" {
		return errorResult(fmt.Errorf("profileName is required"))
	}
	profile := map[string]interface{}{
		"profileName": profileName,
	}
	for _, k := range []string{"coreId", "proxyId", "proxyConfig", "browserLanguage"} {
		if v := strArg(args, k); v != "" {
			profile[k] = v
		}
	}
	for _, k := range []string{"fingerprintArgs", "launchArgs", "tags"} {
		if v := strSliceArg(args, k); len(v) > 0 {
			profile[k] = v
		}
	}
	body := map[string]interface{}{"profile": profile}
	if code := strArg(args, "launchCode"); code != "" {
		body["launchCode"] = code
	}
	res, err := s.client.request(http.MethodPost, "/api/profiles", body)
	if err != nil {
		return errorResult(err)
	}
	return jsonResult(res)
}

func (s *mcpServer) toolLaunchProfile(args map[string]interface{}) map[string]interface{} {
	selector := buildSelector(args)
	if len(selector) == 0 {
		return errorResult(fmt.Errorf("provide one of code, profileId, profileName, keywords, or tags"))
	}
	selector["matchMode"] = "unique"

	launchArgs := strSliceArg(args, "launchArgs")
	if boolArg(args, "headless", false) && !containsHeadlessArg(launchArgs) {
		launchArgs = append(launchArgs, "--headless=new")
	}
	timeoutMs := intArg(args, "timeoutMs")
	if timeoutMs <= 0 {
		timeoutMs = 30000
	}

	body := map[string]interface{}{
		"selector":  selector,
		"timeoutMs": timeoutMs,
	}
	if len(launchArgs) > 0 {
		body["launchArgs"] = launchArgs
	}
	if urls := strSliceArg(args, "startUrls"); len(urls) > 0 {
		body["startUrls"] = urls
	}
	if v, ok := args["skipDefaultStartUrls"].(bool); ok {
		body["skipDefaultStartUrls"] = v
	}

	res, err := s.client.request(http.MethodPost, "/api/runtime/session", body)
	if err != nil {
		return errorResult(err)
	}
	return jsonResult(res)
}

func (s *mcpServer) toolStopProfile(args map[string]interface{}) map[string]interface{} {
	selector := buildSelector(args)
	if len(selector) == 0 {
		return errorResult(fmt.Errorf("provide one of code, profileId, or profileName"))
	}
	res, err := s.client.request(http.MethodPost, "/api/runtime/stop", map[string]interface{}{
		"selector": selector,
	})
	if err != nil {
		return errorResult(err)
	}
	return jsonResult(res)
}

func (s *mcpServer) toolListTabs(args map[string]interface{}) map[string]interface{} {
	debugBase, err := s.client.resolveDebugBaseURL(args)
	if err != nil {
		return errorResult(err)
	}
	targets, err := s.client.listCDPTargets(debugBase)
	if err != nil {
		return errorResult(err)
	}
	pages := make([]cdpTarget, 0, len(targets))
	for _, t := range targets {
		if t.Type == "page" {
			pages = append(pages, t)
		}
	}
	return jsonResult(map[string]interface{}{
		"debugBase": debugBase,
		"count":     len(pages),
		"tabs":      pages,
	})
}

func (s *mcpServer) toolOpenURL(args map[string]interface{}) map[string]interface{} {
	targetURL := strArg(args, "url")
	if targetURL == "" {
		return errorResult(fmt.Errorf("url is required"))
	}
	if boolArg(args, "newTab", false) {
		debugBase, err := s.client.resolveDebugBaseURL(args)
		if err != nil {
			return errorResult(err)
		}
		target, err := s.client.openCDPTarget(debugBase, targetURL)
		if err != nil {
			return errorResult(err)
		}
		if target.WebSocketDebuggerURL != "" {
			_ = waitDocumentReady(s.client, target.WebSocketDebuggerURL, 15*time.Second)
		}
		info, _ := s.client.evalJS(target.WebSocketDebuggerURL, `({ title: document.title, url: location.href })`)
		return jsonResult(map[string]interface{}{"targetId": target.ID, "page": info})
	}

	_, target, err := s.client.resolvePageTarget(args)
	if err != nil {
		return errorResult(err)
	}
	if _, err := s.client.cdpCall(target.WebSocketDebuggerURL, "Page.navigate", map[string]interface{}{
		"url": targetURL,
	}); err != nil {
		return errorResult(err)
	}
	_ = waitDocumentReady(s.client, target.WebSocketDebuggerURL, 15*time.Second)
	info, err := s.client.evalJS(target.WebSocketDebuggerURL, `({ title: document.title, url: location.href })`)
	if err != nil {
		return errorResult(err)
	}
	return jsonResult(map[string]interface{}{"targetId": target.ID, "page": info})
}

func (s *mcpServer) toolGetPageContent(args map[string]interface{}) map[string]interface{} {
	_, target, err := s.client.resolvePageTarget(args)
	if err != nil {
		return errorResult(err)
	}
	selectorJSON, _ := json.Marshal(strArg(args, "selector"))
	format := strArg(args, "format")
	if format == "" {
		format = "text"
	}
	maxChars := intArg(args, "maxChars")
	if maxChars <= 0 {
		maxChars = 12000
	}
	expr := fmt.Sprintf(`(() => {
  const sel = %s;
  const el = sel ? document.querySelector(sel) : document.body;
  if (!el) return { found: false, url: location.href, title: document.title };
  const raw = %q === "html" ? el.outerHTML : (el.innerText || el.textContent || "");
  return {
    found: true,
    url: location.href,
    title: document.title,
    truncated: raw.length > %d,
    length: raw.length,
    content: raw.slice(0, %d)
  };
})()`, string(selectorJSON), format, maxChars, maxChars)

	val, err := s.client.evalJS(target.WebSocketDebuggerURL, expr)
	if err != nil {
		return errorResult(err)
	}
	return jsonResult(val)
}

func (s *mcpServer) toolClick(args map[string]interface{}) map[string]interface{} {
	selector := strArg(args, "selector")
	if selector == "" {
		return errorResult(fmt.Errorf("selector is required"))
	}
	_, target, err := s.client.resolvePageTarget(args)
	if err != nil {
		return errorResult(err)
	}
	selJSON, _ := json.Marshal(selector)
	expr := fmt.Sprintf(`(() => {
  const el = document.querySelector(%s);
  if (!el) return { ok: false, error: "element not found" };
  el.scrollIntoView({ block: "center", inline: "center" });
  const r = el.getBoundingClientRect();
  return { ok: true, x: r.left + r.width / 2, y: r.top + r.height / 2, tag: el.tagName };
})()`, string(selJSON))

	rawVal, err := s.client.evalJS(target.WebSocketDebuggerURL, expr)
	if err != nil {
		return errorResult(err)
	}
	m, _ := rawVal.(map[string]interface{})
	if ok, _ := m["ok"].(bool); !ok {
		return errorResult(fmt.Errorf("click failed: %v", m["error"]))
	}
	x, _ := m["x"].(float64)
	y, _ := m["y"].(float64)
	for _, evt := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
		params := map[string]interface{}{
			"type":       evt,
			"x":          x,
			"y":          y,
			"button":     "left",
			"clickCount": 1,
		}
		if _, err := s.client.cdpCall(target.WebSocketDebuggerURL, "Input.dispatchMouseEvent", params); err != nil {
			return errorResult(err)
		}
	}
	return jsonResult(map[string]interface{}{"ok": true, "selector": selector, "x": x, "y": y})
}

func (s *mcpServer) toolTypeText(args map[string]interface{}) map[string]interface{} {
	selector := strArg(args, "selector")
	if selector == "" {
		return errorResult(fmt.Errorf("selector is required"))
	}
	text, _ := args["text"].(string)
	clearFirst := boolArg(args, "clear", true)
	pressEnter := boolArg(args, "pressEnter", false)

	_, target, err := s.client.resolvePageTarget(args)
	if err != nil {
		return errorResult(err)
	}
	selJSON, _ := json.Marshal(selector)
	focusExpr := fmt.Sprintf(`(() => {
  const el = document.querySelector(%s);
  if (!el) return { ok: false, error: "element not found" };
  el.scrollIntoView({ block: "center", inline: "center" });
  el.focus();
  if (%v && "value" in el) {
    el.value = "";
    el.dispatchEvent(new Event("input", { bubbles: true }));
  }
  return { ok: true };
})()`, string(selJSON), clearFirst)

	rawVal, err := s.client.evalJS(target.WebSocketDebuggerURL, focusExpr)
	if err != nil {
		return errorResult(err)
	}
	m, _ := rawVal.(map[string]interface{})
	if ok, _ := m["ok"].(bool); !ok {
		return errorResult(fmt.Errorf("type_text failed: %v", m["error"]))
	}
	if text != "" {
		if _, err := s.client.cdpCall(target.WebSocketDebuggerURL, "Input.insertText", map[string]interface{}{
			"text": text,
		}); err != nil {
			return errorResult(err)
		}
	}
	if pressEnter {
		for _, evt := range []string{"keyDown", "keyUp"} {
			if _, err := s.client.cdpCall(target.WebSocketDebuggerURL, "Input.dispatchKeyEvent", map[string]interface{}{
				"type":                  evt,
				"key":                   "Enter",
				"code":                  "Enter",
				"windowsVirtualKeyCode": 13,
			}); err != nil {
				return errorResult(err)
			}
		}
	}
	return jsonResult(map[string]interface{}{"ok": true, "selector": selector, "typedLength": len(text)})
}

func (s *mcpServer) toolEvaluateJS(args map[string]interface{}) map[string]interface{} {
	expr := strArg(args, "expression")
	if expr == "" {
		return errorResult(fmt.Errorf("expression is required"))
	}
	_, target, err := s.client.resolvePageTarget(args)
	if err != nil {
		return errorResult(err)
	}
	val, err := s.client.evalJS(target.WebSocketDebuggerURL, expr)
	if err != nil {
		return errorResult(err)
	}
	return jsonResult(map[string]interface{}{"value": val})
}

func (s *mcpServer) toolScreenshot(args map[string]interface{}) map[string]interface{} {
	_, target, err := s.client.resolvePageTarget(args)
	if err != nil {
		return errorResult(err)
	}
	params := map[string]interface{}{"format": "png"}
	if boolArg(args, "fullPage", false) {
		params["captureBeyondViewport"] = true
	}
	raw, err := s.client.cdpCall(target.WebSocketDebuggerURL, "Page.captureScreenshot", params)
	if err != nil {
		return errorResult(err)
	}
	var shot struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(raw, &shot); err != nil {
		return errorResult(err)
	}
	imgBytes, err := base64.StdEncoding.DecodeString(shot.Data)
	if err != nil {
		return errorResult(err)
	}

	savePath := strArg(args, "savePath")
	if savePath == "" {
		f, err := os.CreateTemp("", "ant-browser-shot-*.png")
		if err != nil {
			return errorResult(err)
		}
		savePath = f.Name()
		_ = f.Close()
	} else {
		if err := os.MkdirAll(filepath.Dir(savePath), 0o755); err != nil {
			return errorResult(err)
		}
	}
	if err := os.WriteFile(savePath, imgBytes, 0o644); err != nil {
		return errorResult(err)
	}

	return map[string]interface{}{
		"content": []map[string]interface{}{
			{"type": "text", "text": fmt.Sprintf("Screenshot saved to %s (%d bytes)", savePath, len(imgBytes))},
			{"type": "image", "data": shot.Data, "mimeType": "image/png"},
		},
	}
}

func (s *mcpServer) toolRunAutomationScript(args map[string]interface{}) map[string]interface{} {
	scriptID := strArg(args, "scriptId")
	if scriptID == "" {
		return errorResult(fmt.Errorf("scriptId is required"))
	}
	body := map[string]interface{}{"scriptId": scriptID}
	selector := buildSelector(args)
	if len(selector) > 0 {
		body["selector"] = selector
	}
	if params, ok := args["params"].(map[string]interface{}); ok {
		body["params"] = params
	}
	for _, k := range []string{"useScriptSelector", "useScriptParams"} {
		if v, ok := args[k].(bool); ok {
			body[k] = v
		}
	}
	res, err := s.client.request(http.MethodPost, "/api/automation/scripts/run", body)
	if err != nil {
		return errorResult(err)
	}
	return jsonResult(res)
}

func waitDocumentReady(c *antClient, wsURL string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		val, err := c.evalJS(wsURL, `document.readyState`)
		if err == nil {
			if state, _ := val.(string); state == "complete" || state == "interactive" {
				return nil
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	return nil
}

func buildSelector(args map[string]interface{}) map[string]interface{} {
	sel := map[string]interface{}{}
	for _, k := range []string{"code", "profileId", "profileName"} {
		if v := strArg(args, k); v != "" {
			sel[k] = v
		}
	}
	for _, k := range []string{"keywords", "tags"} {
		if v := strSliceArg(args, k); len(v) > 0 {
			sel[k] = v
		}
	}
	return sel
}

func strArg(args map[string]interface{}, key string) string {
	v, _ := args[key].(string)
	return strings.TrimSpace(v)
}

func intArg(args map[string]interface{}, key string) int {
	switch v := args[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	default:
		return 0
	}
}

func boolArg(args map[string]interface{}, key string, fallback bool) bool {
	if v, ok := args[key].(bool); ok {
		return v
	}
	return fallback
}

func strSliceArg(args map[string]interface{}, key string) []string {
	raw, ok := args[key].([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

func containsHeadlessArg(args []string) bool {
	for _, a := range args {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(a)), "--headless") {
			return true
		}
	}
	return false
}
