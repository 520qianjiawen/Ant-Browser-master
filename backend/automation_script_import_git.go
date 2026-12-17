package backend

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
	"unicode"

	"ant-chrome/backend/internal/automation"
)

const gitCommandTimeout = 60 * time.Second

var gitCommitOIDPattern = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

func containsWhitespaceOrControl(value string) bool {
	for _, r := range value {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func validateGitRepoURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("Git 仓库地址不能为空")
	}
	if strings.HasPrefix(trimmed, "-") {
		return "", fmt.Errorf("非法的 Git 仓库地址: 不能以 '-' 开头")
	}
	if containsWhitespaceOrControl(trimmed) {
		return "", fmt.Errorf("非法的 Git 仓库地址: 包含空白或控制字符")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("Git 仓库地址解析失败: %w", err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", fmt.Errorf("不支持的 Git 仓库协议 %q，仅允许 http/https", parsed.Scheme)
	}
	if strings.TrimSpace(parsed.Host) == "" {
		return "", fmt.Errorf("Git 仓库地址缺少主机名")
	}
	return trimmed, nil
}

func validateGitRef(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if strings.HasPrefix(trimmed, "-") {
		return "", fmt.Errorf("非法的 Git 引用: 不能以 '-' 开头")
	}
	if containsWhitespaceOrControl(trimmed) {
		return "", fmt.Errorf("非法的 Git 引用: 包含空白或控制字符")
	}
	return trimmed, nil
}

func cloneAutomationGitRepository(repoURL string, ref string) (string, func(), error) {
	safeRepoURL, err := validateGitRepoURL(repoURL)
	if err != nil {
		return "", nil, err
	}
	safeRef, err := validateGitRef(ref)
	if err != nil {
		return "", nil, err
	}

	if _, err := exec.LookPath("git"); err != nil {
		return "", nil, fmt.Errorf("未找到 git，可先安装 git 后再导入仓库脚本")
	}

	tempDir, err := os.MkdirTemp("", "ant-automation-git-*")
	if err != nil {
		return "", nil, fmt.Errorf("创建 Git 临时目录失败: %w", err)
	}

	cleanup := func() {
		_ = os.RemoveAll(tempDir)
	}

	if safeRef == "" {
		if err := runGitCommand("", "clone", "--depth", "1", "--", safeRepoURL, tempDir); err != nil {
			cleanup()
			return "", nil, err
		}
		return tempDir, cleanup, nil
	}

	if err := runGitCommand("", "clone", "--depth", "1", "--branch", safeRef, "--single-branch", "--", safeRepoURL, tempDir); err == nil {
		return tempDir, cleanup, nil
	}

	_ = os.RemoveAll(tempDir)
	tempDir, err = os.MkdirTemp("", "ant-automation-git-*")
	if err != nil {
		return "", nil, fmt.Errorf("创建 Git 临时目录失败: %w", err)
	}
	cleanup = func() {
		_ = os.RemoveAll(tempDir)
	}

	if err := runGitCommand("", "clone", "--", safeRepoURL, tempDir); err != nil {
		cleanup()
		return "", nil, err
	}
	if err := checkoutAutomationGitCommit(tempDir, safeRef); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("切换 Git 引用失败: %w", err)
	}
	return tempDir, cleanup, nil
}

func checkoutAutomationGitCommit(workdir, ref string) error {
	// Resolve a single commit before checkout. In git checkout, a ref placed
	// after "--" is a file path, not a branch, tag, or commit.
	output, err := runGitCommandOutput(workdir, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return err
	}
	oid := strings.TrimSpace(string(output))
	if !gitCommitOIDPattern.MatchString(oid) {
		return fmt.Errorf("Git 未返回有效的提交对象 ID")
	}
	return runGitCommand(workdir, "checkout", "--detach", oid, "--")
}

func runGitCommand(workdir string, args ...string) error {
	_, err := runGitCommandOutput(workdir, args...)
	return err
}

func runGitCommandOutput(workdir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitCommandTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", args...)
	if strings.TrimSpace(workdir) != "" {
		cmd.Dir = workdir
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("git %s 超时 (%s)", strings.Join(args, " "), gitCommandTimeout)
		}
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = strings.TrimSpace(string(output))
		}
		if message == "" {
			message = err.Error()
		}
		return nil, fmt.Errorf("git %s 失败: %s", strings.Join(args, " "), message)
	}
	return output, nil
}

func (a *App) loadAutomationGitBundle(repoURL string, ref string, scriptPath string) (automation.ImportedBundle, error) {
	normalizedRepoURL := strings.TrimSpace(repoURL)
	if normalizedRepoURL == "" {
		return automation.ImportedBundle{}, fmt.Errorf("Git 仓库地址不能为空")
	}

	normalizedRef := strings.TrimSpace(ref)
	normalizedScriptPath := strings.TrimSpace(scriptPath)

	repoDir, cleanup, err := cloneAutomationGitRepository(normalizedRepoURL, normalizedRef)
	if err != nil {
		return automation.ImportedBundle{}, err
	}
	defer cleanup()

	bundle, err := automation.ImportBundleFromDirectoryWithOptions(repoDir, normalizedScriptPath, buildAutomationGitImportLabel(normalizedRepoURL, normalizedRef, normalizedScriptPath), a.automationScriptImportOptions())
	if err != nil {
		return automation.ImportedBundle{}, err
	}
	return bundle, nil
}
