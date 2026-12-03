package backend

import (
	"ant-chrome/backend/internal/launchcode"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
)

const mcpServerKey = "ant-browser"

// AutomationMCPClientStatus describes the detection and configuration state of one AI MCP client.
type AutomationMCPClientStatus struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	ConfigPath     string `json:"configPath"`
	Detected       bool   `json:"detected"`
	Configured     bool   `json:"configured"`
	CurrentCommand string `json:"currentCommand,omitempty"`
	Matches        bool   `json:"matches"`
}

// AutomationMCPStatus describes local ant-browser-mcp readiness and detected AI client configs.
type AutomationMCPStatus struct {
	BinaryReady       bool                        `json:"binaryReady"`
	BinaryPath        string                      `json:"binaryPath"`
	BundledBinaryPath string                      `json:"bundledBinaryPath,omitempty"`
	LaunchBaseURL     string                      `json:"launchBaseUrl"`
	APIAuthEnabled    bool                        `json:"apiAuthEnabled"`
	APIAuthHeader     string                      `json:"apiAuthHeader"`
	SnippetJSON       string                      `json:"snippetJson"`
	Clients           []AutomationMCPClientStatus `json:"clients"`
}

// AutomationMCPInstallClientResult describes the outcome of writing one AI client MCP config.
type AutomationMCPInstallClientResult struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ConfigPath string `json:"configPath"`
	OK         bool   `json:"ok"`
	Message    string `json:"message"`
}

// AutomationMCPInstallResult describes the overall result of one-click MCP setup.
type AutomationMCPInstallResult struct {
	OK         bool                               `json:"ok"`
	BinaryPath string                             `json:"binaryPath"`
	Message    string                             `json:"message"`
	Results    []AutomationMCPInstallClientResult `json:"results"`
	Status     AutomationMCPStatus                `json:"status"`
}

type mcpClientSpec struct {
	ID          string
	Name        string
	ConfigPath  func(goos, homeDir, appDataDir string) string
	DetectPaths func(goos, homeDir, appDataDir string) []string
}

func supportedMCPClientSpecs() []mcpClientSpec {
	return []mcpClientSpec{
		{
			ID:   "antigravity",
			Name: "Antigravity",
			ConfigPath: func(_, homeDir, _ string) string {
				return filepath.Join(homeDir, ".gemini", "config", "mcp_config.json")
			},
			DetectPaths: func(_, homeDir, _ string) []string {
				return []string{filepath.Join(homeDir, ".gemini")}
			},
		},
		{
			ID:   "claude_desktop",
			Name: "Claude Desktop",
			ConfigPath: func(goos, homeDir, appDataDir string) string {
				switch goos {
				case "darwin":
					return filepath.Join(homeDir, "Library", "Application Support", "Claude", "claude_desktop_config.json")
				case "windows":
					base := appDataDir
					if base == "" {
						base = filepath.Join(homeDir, "AppData", "Roaming")
					}
					return filepath.Join(base, "Claude", "claude_desktop_config.json")
				default:
					return filepath.Join(homeDir, ".config", "Claude", "claude_desktop_config.json")
				}
			},
			DetectPaths: func(goos, homeDir, appDataDir string) []string {
				switch goos {
				case "darwin":
					return []string{
						filepath.Join(homeDir, "Library", "Application Support", "Claude"),
						"/Applications/Claude.app",
					}
				case "windows":
					base := appDataDir
					if base == "" {
						base = filepath.Join(homeDir, "AppData", "Roaming")
					}
					return []string{filepath.Join(base, "Claude")}
				default:
					return []string{filepath.Join(homeDir, ".config", "Claude")}
				}
			},
		},
		{
			ID:   "cursor",
			Name: "Cursor",
			ConfigPath: func(goos, homeDir, _ string) string {
				return filepath.Join(homeDir, ".cursor", "mcp.json")
			},
			DetectPaths: func(goos, homeDir, _ string) []string {
				paths := []string{filepath.Join(homeDir, ".cursor")}
				if goos == "darwin" {
					paths = append(paths, "/Applications/Cursor.app")
				}
				return paths
			},
		},
		{
			ID:   "claude_code",
			Name: "Claude Code",
			ConfigPath: func(_, homeDir, _ string) string {
				return filepath.Join(homeDir, ".claude.json")
			},
			DetectPaths: func(_, homeDir, _ string) []string {
				return []string{
					filepath.Join(homeDir, ".claude.json"),
					filepath.Join(homeDir, ".claude"),
				}
			},
		},
		{
			ID:   "windsurf",
			Name: "Windsurf",
			ConfigPath: func(goos, homeDir, _ string) string {
				return filepath.Join(homeDir, ".codeium", "windsurf", "mcp_config.json")
			},
			DetectPaths: func(goos, homeDir, _ string) []string {
				paths := []string{filepath.Join(homeDir, ".codeium", "windsurf")}
				if goos == "darwin" {
					paths = append(paths, "/Applications/Windsurf.app")
				}
				return paths
			},
		},
	}
}

// AutomationMCPGetStatus returns local ant-browser-mcp availability and detected AI client config states.
func (a *App) AutomationMCPGetStatus() (AutomationMCPStatus, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return AutomationMCPStatus{}, fmt.Errorf("无法解析用户主目录: %w", err)
	}
	return a.automationMCPStatusForEnv(goruntime.GOOS, homeDir, os.Getenv("APPDATA"), a.currentExeDir()), nil
}

// AutomationMCPInstallClients installs/updates ant-browser-mcp binary and merges MCP entries into selected AI clients.
func (a *App) AutomationMCPInstallClients(clientIDs []string) (AutomationMCPInstallResult, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return AutomationMCPInstallResult{}, fmt.Errorf("无法解析用户主目录: %w", err)
	}
	return a.automationMCPInstallClientsForEnv(goruntime.GOOS, homeDir, os.Getenv("APPDATA"), a.currentExeDir(), clientIDs)
}

func (a *App) currentExeDir() string {
	exePath, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exePath)
}

func mcpBinaryFileName(goos string) string {
	if goos == "windows" {
		return "ant-browser-mcp.exe"
	}
	return "ant-browser-mcp"
}

func mcpManagedBinaryPath(goos, homeDir string, fallbackResolve func(string) string) string {
	binName := mcpBinaryFileName(goos)
	if strings.TrimSpace(homeDir) != "" {
		return filepath.Join(homeDir, ".ant-browser", "bin", binName)
	}
	if fallbackResolve != nil {
		return fallbackResolve(filepath.Join("bin", binName))
	}
	return binName
}

func (a *App) mcpLaunchEnv(maskSecret bool) (string, bool, string, map[string]string) {
	port := 19876
	authEnabled := false
	authHeader := launchcode.DefaultAPIKeyHeader
	apiKey := ""

	if a.config != nil {
		if a.config.LaunchServer.Port > 0 {
			port = a.config.LaunchServer.Port
		}
		if strings.TrimSpace(a.config.LaunchServer.Auth.Header) != "" {
			authHeader = strings.TrimSpace(a.config.LaunchServer.Auth.Header)
		}
		apiKey = strings.TrimSpace(a.config.LaunchServer.Auth.APIKey)
		authEnabled = a.config.LaunchServer.Auth.Enabled && apiKey != ""
	}
	if a.launchServer != nil {
		if p := a.launchServer.Port(); p > 0 {
			port = p
		}
		if h := strings.TrimSpace(a.launchServer.APIAuthHeader()); h != "" {
			authHeader = h
		}
		if a.launchServer.APIAuthEnabled() {
			authEnabled = true
		}
	}

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	env := map[string]string{
		"ANT_BROWSER_URL": baseURL,
	}
	if authEnabled {
		if maskSecret {
			env["ANT_BROWSER_API_KEY"] = "<YOUR_API_KEY>"
		} else {
			env["ANT_BROWSER_API_KEY"] = apiKey
		}
		if !strings.EqualFold(authHeader, launchcode.DefaultAPIKeyHeader) {
			env["ANT_BROWSER_API_HEADER"] = authHeader
		}
	}
	return baseURL, authEnabled, authHeader, env
}

func (a *App) mcpBundledOrExistingSource(goos, homeDir, exeDir string) string {
	binName := mcpBinaryFileName(goos)
	candidates := make([]string, 0, 4)
	if strings.TrimSpace(exeDir) != "" {
		candidates = append(candidates, filepath.Join(exeDir, "bin", binName))
	}
	candidates = append(candidates, a.resolveAppPath(filepath.Join("bin", binName)))
	if strings.TrimSpace(homeDir) != "" {
		candidates = append(candidates, filepath.Join(homeDir, ".gemini", "antigravity", "bin", binName))
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

func (a *App) automationMCPStatusForEnv(goos, homeDir, appDataDir, exeDir string) AutomationMCPStatus {
	targetBin := mcpManagedBinaryPath(goos, homeDir, a.resolveAppPath)
	bundledBin := a.mcpBundledOrExistingSource(goos, homeDir, exeDir)

	binaryReady := false
	if info, err := os.Stat(targetBin); err == nil && !info.IsDir() {
		binaryReady = true
	} else if bundledBin != "" {
		binaryReady = true
	}

	baseURL, authEnabled, authHeader, maskedEnv := a.mcpLaunchEnv(true)
	snippetPayload := map[string]interface{}{
		"mcpServers": map[string]interface{}{
			mcpServerKey: map[string]interface{}{
				"command": targetBin,
				"args":    []string{},
				"env":     maskedEnv,
			},
		},
	}
	var snippetBuf bytes.Buffer
	snippetEnc := json.NewEncoder(&snippetBuf)
	snippetEnc.SetEscapeHTML(false)
	snippetEnc.SetIndent("", "  ")
	_ = snippetEnc.Encode(snippetPayload)
	snippetStr := strings.TrimRight(snippetBuf.String(), "\n")

	specs := supportedMCPClientSpecs()
	clients := make([]AutomationMCPClientStatus, 0, len(specs))
	for _, spec := range specs {
		cfgPath := spec.ConfigPath(goos, homeDir, appDataDir)
		detected := pathExists(cfgPath)
		if !detected && spec.DetectPaths != nil {
			for _, probe := range spec.DetectPaths(goos, homeDir, appDataDir) {
				if pathExists(probe) {
					detected = true
					break
				}
			}
		}

		configured, currentCmd, matches := inspectClientMCPConfig(cfgPath, targetBin, bundledBin, baseURL)
		clients = append(clients, AutomationMCPClientStatus{
			ID:             spec.ID,
			Name:           spec.Name,
			ConfigPath:     cfgPath,
			Detected:       detected,
			Configured:     configured,
			CurrentCommand: currentCmd,
			Matches:        matches,
		})
	}

	return AutomationMCPStatus{
		BinaryReady:       binaryReady,
		BinaryPath:        targetBin,
		BundledBinaryPath: bundledBin,
		LaunchBaseURL:     baseURL,
		APIAuthEnabled:    authEnabled,
		APIAuthHeader:     authHeader,
		SnippetJSON:       snippetStr,
		Clients:           clients,
	}
}

func (a *App) automationMCPInstallClientsForEnv(goos, homeDir, appDataDir, exeDir string, clientIDs []string) (AutomationMCPInstallResult, error) {
	if len(clientIDs) == 0 {
		return AutomationMCPInstallResult{}, fmt.Errorf("请至少选择一个 AI 客户端")
	}

	targetBin, err := a.ensureMCPBinaryForEnv(goos, homeDir, exeDir)
	if err != nil {
		return AutomationMCPInstallResult{}, err
	}

	_, _, _, writeEnv := a.mcpLaunchEnv(false)
	specMap := make(map[string]mcpClientSpec)
	for _, spec := range supportedMCPClientSpecs() {
		specMap[spec.ID] = spec
	}

	seen := make(map[string]struct{}, len(clientIDs))
	results := make([]AutomationMCPInstallClientResult, 0, len(clientIDs))
	successCount := 0
	for _, rawID := range clientIDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}

		spec, ok := specMap[id]
		if !ok {
			results = append(results, AutomationMCPInstallClientResult{
				ID:      id,
				Name:    id,
				OK:      false,
				Message: fmt.Sprintf("不支持的客户端: %s", id),
			})
			continue
		}

		cfgPath := spec.ConfigPath(goos, homeDir, appDataDir)
		if writeErr := upsertMCPClientJSONConfig(cfgPath, targetBin, writeEnv); writeErr != nil {
			results = append(results, AutomationMCPInstallClientResult{
				ID:         spec.ID,
				Name:       spec.Name,
				ConfigPath: cfgPath,
				OK:         false,
				Message:    writeErr.Error(),
			})
			continue
		}

		successCount++
		results = append(results, AutomationMCPInstallClientResult{
			ID:         spec.ID,
			Name:       spec.Name,
			ConfigPath: cfgPath,
			OK:         true,
			Message:    "配置写入成功",
		})
	}

	status := a.automationMCPStatusForEnv(goos, homeDir, appDataDir, exeDir)
	allOK := successCount > 0 && successCount == len(results)
	message := fmt.Sprintf("已成功配置 %d/%d 个 AI 客户端", successCount, len(results))
	if successCount == 0 {
		message = "MCP 配置写入失败，请检查各客户端错误详情"
	}

	return AutomationMCPInstallResult{
		OK:         allOK,
		BinaryPath: targetBin,
		Message:    message,
		Results:    results,
		Status:     status,
	}, nil
}

func (a *App) ensureMCPBinaryForEnv(goos, homeDir, exeDir string) (string, error) {
	targetBin := mcpManagedBinaryPath(goos, homeDir, a.resolveAppPath)
	sourceBin := a.mcpBundledOrExistingSource(goos, homeDir, exeDir)

	if sourceBin != "" && !pathsEqual(sourceBin, targetBin) {
		same, err := filesHaveSameSHA256(sourceBin, targetBin)
		if err != nil || !same {
			if copyErr := copyExecutableFileAtomic(sourceBin, targetBin); copyErr != nil {
				return "", fmt.Errorf("部署 ant-browser-mcp 失败: %w", copyErr)
			}
		}
		return targetBin, nil
	}

	if info, err := os.Stat(targetBin); err == nil && !info.IsDir() {
		return targetBin, nil
	}

	if sourceRoot := a.findMCPSourceRoot(); sourceRoot != "" {
		if err := os.MkdirAll(filepath.Dir(targetBin), 0o755); err != nil {
			return "", fmt.Errorf("创建 MCP 目录失败: %w", err)
		}
		cmd := exec.Command("go", "build", "-o", targetBin, "./backend/cmd/ant-browser-mcp")
		cmd.Dir = sourceRoot
		if out, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("编译 ant-browser-mcp 失败: %v (%s)", err, strings.TrimSpace(string(out)))
		}
		if goos != "windows" {
			_ = os.Chmod(targetBin, 0o755)
		}
		return targetBin, nil
	}

	return "", fmt.Errorf("未找到内置 ant-browser-mcp 程序，请确认应用安装包完整（预期位置：%s）", targetBin)
}

func (a *App) findMCPSourceRoot() string {
	candidates := make([]string, 0, 3)
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, cwd)
	}
	if strings.TrimSpace(a.appRoot) != "" {
		candidates = append(candidates, a.appRoot)
	}
	for _, root := range candidates {
		mainFile := filepath.Join(root, "backend", "cmd", "ant-browser-mcp", "main.go")
		if info, err := os.Stat(mainFile); err == nil && !info.IsDir() {
			if _, goErr := exec.LookPath("go"); goErr == nil {
				return root
			}
		}
	}
	return ""
}

func inspectClientMCPConfig(cfgPath, targetBin, bundledBin, expectedURL string) (configured bool, currentCmd string, matches bool) {
	data, err := os.ReadFile(cfgPath)
	if err != nil || len(bytes.TrimSpace(data)) == 0 {
		return false, "", false
	}

	var root map[string]interface{}
	if err := json.Unmarshal(data, &root); err != nil {
		return false, "", false
	}
	servers, ok := root["mcpServers"].(map[string]interface{})
	if !ok {
		return false, "", false
	}
	entry, ok := servers[mcpServerKey].(map[string]interface{})
	if !ok {
		return false, "", false
	}

	cmd, _ := entry["command"].(string)
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return false, "", false
	}

	envMap, _ := entry["env"].(map[string]interface{})
	entryURL, _ := envMap["ANT_BROWSER_URL"].(string)
	entryURL = strings.TrimRight(strings.TrimSpace(entryURL), "/")
	expected := strings.TrimRight(strings.TrimSpace(expectedURL), "/")

	cmdMatches := pathsEqual(cmd, targetBin) || (bundledBin != "" && pathsEqual(cmd, bundledBin))
	if !cmdMatches {
		if info, err := os.Stat(cmd); err == nil && !info.IsDir() && strings.Contains(strings.ToLower(filepath.Base(cmd)), "ant-browser-mcp") {
			cmdMatches = true
		}
	}
	urlMatches := entryURL == "" || entryURL == expected
	return true, cmd, cmdMatches && urlMatches
}

func upsertMCPClientJSONConfig(cfgPath, binaryPath string, envMap map[string]string) error {
	var root map[string]interface{}

	data, err := os.ReadFile(cfgPath)
	if err == nil {
		if len(bytes.TrimSpace(data)) > 0 {
			if err := json.Unmarshal(data, &root); err != nil {
				return fmt.Errorf("现有配置文件不是有效 JSON (%s): %w", cfgPath, err)
			}
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("读取配置失败 (%s): %w", cfgPath, err)
	}
	if root == nil {
		root = make(map[string]interface{})
	}

	var servers map[string]interface{}
	if rawServers, exists := root["mcpServers"]; exists && rawServers != nil {
		typed, ok := rawServers.(map[string]interface{})
		if !ok {
			return fmt.Errorf("现有配置文件中的 mcpServers 字段不是对象 (%s)", cfgPath)
		}
		servers = typed
	} else {
		servers = make(map[string]interface{})
	}

	envOut := make(map[string]string, len(envMap))
	for k, v := range envMap {
		envOut[k] = v
	}

	servers[mcpServerKey] = map[string]interface{}{
		"command": binaryPath,
		"args":    []string{},
		"env":     envOut,
	}
	root["mcpServers"] = servers

	var encodedBuf bytes.Buffer
	enc := json.NewEncoder(&encodedBuf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(root); err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}
	encoded := encodedBuf.Bytes()

	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}

	perm := os.FileMode(0o644)
	if _, hasSecret := envMap["ANT_BROWSER_API_KEY"]; hasSecret {
		perm = 0o600
	}

	tmp, err := os.CreateTemp(filepath.Dir(cfgPath), ".mcp-config-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时配置文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(encoded); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写入配置失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时配置失败: %w", err)
	}
	_ = os.Chmod(tmpPath, perm)
	if err := os.Rename(tmpPath, cfgPath); err != nil {
		return fmt.Errorf("替换配置文件失败: %w", err)
	}
	cleanup = false
	return nil
}

func copyExecutableFileAtomic(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(filepath.Dir(dst), ".ant-browser-mcp-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func filesHaveSameSHA256(pathA, pathB string) (bool, error) {
	infoA, err := os.Stat(pathA)
	if err != nil {
		return false, err
	}
	infoB, err := os.Stat(pathB)
	if err != nil {
		return false, err
	}
	if infoA.Size() != infoB.Size() {
		return false, nil
	}
	sumA, err := fileSHA256(pathA)
	if err != nil {
		return false, err
	}
	sumB, err := fileSHA256(pathB)
	if err != nil {
		return false, err
	}
	return bytes.Equal(sumA, sumB), nil
}

func fileSHA256(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

func pathExists(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

func pathsEqual(a, b string) bool {
	if strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" {
		return false
	}
	cleanA := filepath.Clean(a)
	cleanB := filepath.Clean(b)
	if goruntime.GOOS == "windows" {
		return strings.EqualFold(cleanA, cleanB)
	}
	return cleanA == cleanB
}
