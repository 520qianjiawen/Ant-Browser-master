package backend

import (
	"ant-chrome/backend/internal/config"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutomationMCPStatusAndInstallPreservesExistingServers(t *testing.T) {
	homeDir := t.TempDir()
	exeDir := t.TempDir()
	bundledBin := filepath.Join(exeDir, "bin", "ant-browser-mcp")
	if err := os.MkdirAll(filepath.Dir(bundledBin), 0o755); err != nil {
		t.Fatalf("mkdir bundled bin failed: %v", err)
	}
	if err := os.WriteFile(bundledBin, []byte("fake-mcp-binary"), 0o755); err != nil {
		t.Fatalf("write bundled bin failed: %v", err)
	}

	antigravityCfg := filepath.Join(homeDir, ".gemini", "config", "mcp_config.json")
	if err := os.MkdirAll(filepath.Dir(antigravityCfg), 0o755); err != nil {
		t.Fatalf("mkdir antigravity dir failed: %v", err)
	}
	if err := os.WriteFile(antigravityCfg, []byte(`{"mcpServers":{"other-server":{"command":"npx","args":["-y","other"]}}}`), 0o644); err != nil {
		t.Fatalf("write existing antigravity cfg failed: %v", err)
	}

	cfg := config.DefaultConfig()
	cfg.LaunchServer.Port = 19876
	cfg.LaunchServer.Auth.Enabled = true
	cfg.LaunchServer.Auth.APIKey = "super-secret-key"

	app := NewApp(t.TempDir())
	app.config = cfg

	status := app.automationMCPStatusForEnv("darwin", homeDir, "", exeDir)
	if !status.BinaryReady {
		t.Fatalf("expected BinaryReady=true when bundled binary exists")
	}
	if !strings.Contains(status.SnippetJSON, "<YOUR_API_KEY>") || strings.Contains(status.SnippetJSON, "super-secret-key") {
		t.Fatalf("expected masked API key in SnippetJSON, got:\n%s", status.SnippetJSON)
	}

	res, err := app.automationMCPInstallClientsForEnv("darwin", homeDir, "", exeDir, []string{"antigravity", "cursor"})
	if err != nil {
		t.Fatalf("automationMCPInstallClientsForEnv failed: %v", err)
	}
	if !res.OK || len(res.Results) != 2 {
		t.Fatalf("unexpected install result: %#v", res)
	}
	if _, err := os.Stat(res.BinaryPath); err != nil {
		t.Fatalf("expected deployed binary at %s: %v", res.BinaryPath, err)
	}

	// Verify existing other-server is preserved and ant-browser is configured with real key
	raw, err := os.ReadFile(antigravityCfg)
	if err != nil {
		t.Fatalf("read updated antigravity cfg failed: %v", err)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal updated cfg failed: %v", err)
	}
	servers := parsed["mcpServers"].(map[string]interface{})
	if _, ok := servers["other-server"]; !ok {
		t.Fatalf("expected existing other-server to be preserved")
	}
	antEntry := servers["ant-browser"].(map[string]interface{})
	if antEntry["command"] != res.BinaryPath {
		t.Fatalf("ant-browser command = %v, want %s", antEntry["command"], res.BinaryPath)
	}
	envMap := antEntry["env"].(map[string]interface{})
	if envMap["ANT_BROWSER_API_KEY"] != "super-secret-key" {
		t.Fatalf("expected API key in written client config")
	}

	// Status should now show both antigravity and cursor configured & matching
	after := app.automationMCPStatusForEnv("darwin", homeDir, "", exeDir)
	configuredCount := 0
	for _, client := range after.Clients {
		if client.ID == "antigravity" || client.ID == "cursor" {
			if !client.Configured || !client.Matches {
				t.Fatalf("expected %s to be configured & matching: %#v", client.ID, client)
			}
			configuredCount++
		}
	}
	if configuredCount != 2 {
		t.Fatalf("configuredCount = %d, want 2", configuredCount)
	}
}

func TestAutomationMCPInstallRejectsInvalidExistingJSON(t *testing.T) {
	homeDir := t.TempDir()
	exeDir := t.TempDir()
	bundledBin := filepath.Join(exeDir, "bin", "ant-browser-mcp")
	if err := os.MkdirAll(filepath.Dir(bundledBin), 0o755); err != nil {
		t.Fatalf("mkdir bundled bin failed: %v", err)
	}
	if err := os.WriteFile(bundledBin, []byte("fake-mcp-binary"), 0o755); err != nil {
		t.Fatalf("write bundled bin failed: %v", err)
	}

	cursorCfg := filepath.Join(homeDir, ".cursor", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(cursorCfg), 0o755); err != nil {
		t.Fatalf("mkdir cursor dir failed: %v", err)
	}
	if err := os.WriteFile(cursorCfg, []byte("{corrupt json"), 0o644); err != nil {
		t.Fatalf("write corrupt cfg failed: %v", err)
	}

	app := NewApp(t.TempDir())
	app.config = config.DefaultConfig()
	res, err := app.automationMCPInstallClientsForEnv("darwin", homeDir, "", exeDir, []string{"cursor"})
	if err != nil {
		t.Fatalf("unexpected top-level error: %v", err)
	}
	if res.OK || len(res.Results) != 1 || res.Results[0].OK {
		t.Fatalf("expected corrupt config failure without overwriting, got: %#v", res)
	}
	content, _ := os.ReadFile(cursorCfg)
	if string(content) != "{corrupt json" {
		t.Fatalf("corrupt config file was unexpectedly overwritten: %q", string(content))
	}
}

func TestAutomationMCPInstallCodexTOMLPreservesExistingSectionsAndReplacesCleanly(t *testing.T) {
	homeDir := t.TempDir()
	exeDir := t.TempDir()
	t.Setenv("CODEX_HOME", "")

	bundledBin := filepath.Join(exeDir, "bin", "ant-browser-mcp")
	if err := os.MkdirAll(filepath.Dir(bundledBin), 0o755); err != nil {
		t.Fatalf("mkdir bundled bin failed: %v", err)
	}
	if err := os.WriteFile(bundledBin, []byte("fake-mcp-binary"), 0o755); err != nil {
		t.Fatalf("write bundled bin failed: %v", err)
	}

	codexCfg := filepath.Join(homeDir, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(codexCfg), 0o755); err != nil {
		t.Fatalf("mkdir codex dir failed: %v", err)
	}
	initialTOML := `# User comment
model = "gpt-5"

[mcp_servers.blender]
command = "uv"
args = ["run", "blender-mcp"]

[mcp_servers.ant-browser]
command = "/old/path/ant-browser-mcp"
args = []

[mcp_servers.ant-browser.env]
ANT_BROWSER_URL = "http://127.0.0.1:9999"

[tui]
theme = "dark"
`
	if err := os.WriteFile(codexCfg, []byte(initialTOML), 0o600); err != nil {
		t.Fatalf("write codex config.toml failed: %v", err)
	}

	cfg := config.DefaultConfig()
	cfg.LaunchServer.Port = 19876
	app := NewApp(t.TempDir())
	app.config = cfg

	before := app.automationMCPStatusForEnv("darwin", homeDir, "", exeDir)
	if !strings.Contains(before.SnippetTOML, "[mcp_servers.ant-browser]") {
		t.Fatalf("expected SnippetTOML in status, got: %q", before.SnippetTOML)
	}

	res, err := app.automationMCPInstallClientsForEnv("darwin", homeDir, "", exeDir, []string{"codex"})
	if err != nil {
		t.Fatalf("install codex failed: %v", err)
	}
	if !res.OK || len(res.Results) != 1 || !res.Results[0].OK {
		t.Fatalf("unexpected codex install result: %#v", res)
	}

	updatedBytes, err := os.ReadFile(codexCfg)
	if err != nil {
		t.Fatalf("read updated codex config.toml failed: %v", err)
	}
	updated := string(updatedBytes)
	if !strings.Contains(updated, "# User comment") || !strings.Contains(updated, `[mcp_servers.blender]`) || !strings.Contains(updated, `[tui]`) {
		t.Fatalf("expected existing TOML comments and sections preserved, got:\n%s", updated)
	}
	if strings.Contains(updated, "/old/path/ant-browser-mcp") || strings.Contains(updated, "9999") {
		t.Fatalf("expected old ant-browser section replaced, got:\n%s", updated)
	}
	if strings.Count(updated, "[mcp_servers.ant-browser]") != 1 {
		t.Fatalf("expected exactly one [mcp_servers.ant-browser] section, got:\n%s", updated)
	}

	after := app.automationMCPStatusForEnv("darwin", homeDir, "", exeDir)
	var codexStatus *AutomationMCPClientStatus
	for i := range after.Clients {
		if after.Clients[i].ID == "codex" {
			codexStatus = &after.Clients[i]
			break
		}
	}
	if codexStatus == nil || !codexStatus.Detected || !codexStatus.Configured || !codexStatus.Matches {
		t.Fatalf("expected codex status configured & matching, got: %#v", codexStatus)
	}
}
