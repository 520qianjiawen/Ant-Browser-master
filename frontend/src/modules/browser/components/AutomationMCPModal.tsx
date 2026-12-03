import { useEffect, useState } from "react";
import { CheckCircle2, Copy, Plug, RefreshCw } from "lucide-react";
import { Badge, Button, Modal, toast } from "../../../shared/components";
import {
  fetchAutomationMCPStatus,
  installAutomationMCPClients,
  type AutomationMCPClientStatus,
  type AutomationMCPInstallClientResult,
  type AutomationMCPStatus,
} from "../automationMcpApi";
import { copyToClipboard } from "../pages/AutomationPage.helpers";

interface AutomationMCPModalProps {
  open: boolean;
  onClose: () => void;
}

export function AutomationMCPModal({ open, onClose }: AutomationMCPModalProps) {
  const [status, setStatus] = useState<AutomationMCPStatus | null>(null);
  const [loading, setLoading] = useState(false);
  const [installing, setInstalling] = useState(false);
  const [error, setError] = useState("");
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [installResults, setInstallResults] = useState<AutomationMCPInstallClientResult[]>([]);
  const [snippetTab, setSnippetTab] = useState<"json" | "toml">("json");

  const applyDefaultSelection = (clients: AutomationMCPClientStatus[]) => {
    const preselected = clients
      .filter((item) => item.detected || item.configured)
      .map((item) => item.id);
    if (preselected.length > 0) {
      setSelectedIds(preselected);
      return;
    }
    const antigravity = clients.find((item) => item.id === "antigravity");
    setSelectedIds(antigravity ? [antigravity.id] : []);
  };

  const loadStatus = async (preserveSelection = false) => {
    setLoading(true);
    setError("");
    try {
      const next = await fetchAutomationMCPStatus();
      setStatus(next);
      if (!preserveSelection) {
        applyDefaultSelection(next.clients || []);
      }
    } catch (err: any) {
      setError(err?.message || "读取 MCP 配置状态失败");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (!open) return;
    setInstallResults([]);
    void loadStatus(false);
  }, [open]);

  const toggleClient = (id: string) => {
    setSelectedIds((prev) =>
      prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id],
    );
  };

  const handleInstall = async () => {
    if (selectedIds.length === 0) {
      toast.warning("请至少选择一个 AI 客户端");
      return;
    }
    setInstalling(true);
    setError("");
    try {
      const res = await installAutomationMCPClients(selectedIds);
      setInstallResults(res.results || []);
      if (res.status) {
        setStatus(res.status);
      }
      if (res.ok) {
        toast.success(res.message || "MCP 配置写入成功");
      } else {
        toast.warning(res.message || "部分客户端配置未成功，请查看详情");
      }
    } catch (err: any) {
      const msg = err?.message || "MCP 一键配置失败";
      setError(msg);
      toast.error(msg);
    } finally {
      setInstalling(false);
    }
  };

  const activeSnippet = snippetTab === "toml" ? status?.snippetToml : status?.snippetJson;

  const handleCopySnippet = async () => {
    if (!activeSnippet) return;
    await copyToClipboard(
      activeSnippet,
      snippetTab === "toml" ? "Codex TOML 配置" : "通用 MCP JSON 配置",
    );
  };

  return (
    <Modal
      open={open}
      onClose={() => {
        if (!installing) onClose();
      }}
      title="AI 一键配置 MCP"
      width="680px"
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={installing}>
            关闭
          </Button>
          <Button
            onClick={() => void handleInstall()}
            loading={installing}
            disabled={loading || selectedIds.length === 0}
          >
            <Plug className="h-4 w-4" />
            一键写入配置 ({selectedIds.length})
          </Button>
        </>
      }
    >
      <div className="space-y-4 text-sm">
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-2.5 text-xs">
          <div className="space-y-1 min-w-0">
            <div className="flex items-center gap-2">
              <span className="font-medium text-[var(--color-text-primary)]">
                控制接口：{status?.launchBaseUrl || "http://127.0.0.1:19876"}
              </span>
              <Badge variant={status?.binaryReady ? "success" : "warning"}>
                {status?.binaryReady ? "MCP 服务程序就绪" : "首次写入时自动部署"}
              </Badge>
            </div>
            <div className="font-mono text-[var(--color-text-muted)] truncate" title={status?.binaryPath}>
              服务路径：{status?.binaryPath || "~/.ant-browser/bin/ant-browser-mcp"}
            </div>
          </div>
          <Button
            size="sm"
            variant="secondary"
            onClick={() => void loadStatus(true)}
            loading={loading}
          >
            <RefreshCw className="h-3.5 w-3.5" />
            刷新检测
          </Button>
        </div>

        {error && (
          <div className="rounded-lg border border-[var(--color-error)]/40 bg-[var(--color-error)]/10 px-3 py-2 text-xs text-[var(--color-error)]">
            {error}
          </div>
        )}

        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <span className="font-medium text-[var(--color-text-primary)]">
              选择要自动配置的 AI 客户端
            </span>
            <span className="text-xs text-[var(--color-text-muted)]">
              仅新增或更新 ant-browser 节点，保留其他 MCP 配置
            </span>
          </div>

          <div className="space-y-2">
            {(status?.clients || []).map((client) => {
              const checked = selectedIds.includes(client.id);
              const writeResult = installResults.find((item) => item.id === client.id);
              return (
                <label
                  key={client.id}
                  className={`flex cursor-pointer items-start justify-between gap-3 rounded-lg border px-3 py-2.5 transition-colors ${
                    checked
                      ? "border-[var(--color-accent)] bg-[var(--color-accent-muted)]"
                      : "border-[var(--color-border-default)] hover:border-[var(--color-accent)]"
                  }`}
                >
                  <div className="flex items-start gap-2.5 min-w-0">
                    <input
                      type="checkbox"
                      className="mt-1 shrink-0"
                      checked={checked}
                      onChange={() => toggleClient(client.id)}
                    />
                    <div className="min-w-0 space-y-0.5">
                      <div className="flex items-center gap-2 flex-wrap">
                        <span className="font-medium text-[var(--color-text-primary)]">
                          {client.name}
                        </span>
                        {client.configured && client.matches ? (
                          <Badge variant="success">已配置</Badge>
                        ) : client.configured ? (
                          <Badge variant="warning">路径需更新</Badge>
                        ) : client.detected ? (
                          <Badge variant="info">已检测到</Badge>
                        ) : (
                          <Badge variant="default">未检测到</Badge>
                        )}
                      </div>
                      <div
                        className="font-mono text-xs text-[var(--color-text-muted)] truncate"
                        title={client.configPath}
                      >
                        {client.configPath}
                      </div>
                      {writeResult && (
                        <div
                          className={`text-xs ${
                            writeResult.ok ? "text-[var(--color-success)]" : "text-[var(--color-error)]"
                          }`}
                        >
                          {writeResult.ok ? "✓ " : "✗ "}
                          {writeResult.message}
                        </div>
                      )}
                    </div>
                  </div>
                  {client.configured && client.matches && (
                    <CheckCircle2 className="h-4 w-4 text-[var(--color-success)] shrink-0 mt-1" />
                  )}
                </label>
              );
            })}
          </div>
        </div>

        <div className="space-y-1.5">
          <div className="flex items-center justify-between gap-2 flex-wrap">
            <div className="flex items-center gap-2">
              <span className="text-xs font-medium text-[var(--color-text-secondary)]">
                手动配置片段
              </span>
              <div className="inline-flex rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-0.5 text-xs">
                <button
                  type="button"
                  onClick={() => setSnippetTab("json")}
                  className={`rounded px-2 py-0.5 cursor-pointer transition-colors ${
                    snippetTab === "json"
                      ? "bg-[var(--color-accent)] text-white"
                      : "text-[var(--color-text-secondary)] hover:text-[var(--color-text-primary)]"
                  }`}
                >
                  JSON (通用)
                </button>
                <button
                  type="button"
                  onClick={() => setSnippetTab("toml")}
                  className={`rounded px-2 py-0.5 cursor-pointer transition-colors ${
                    snippetTab === "toml"
                      ? "bg-[var(--color-accent)] text-white"
                      : "text-[var(--color-text-secondary)] hover:text-[var(--color-text-primary)]"
                  }`}
                >
                  TOML (Codex)
                </button>
              </div>
            </div>
            <Button
              size="sm"
              variant="secondary"
              onClick={() => void handleCopySnippet()}
              disabled={!activeSnippet}
            >
              <Copy className="h-3.5 w-3.5" />
              {snippetTab === "toml" ? "复制 TOML" : "复制 JSON"}
            </Button>
          </div>
          <pre className="max-h-40 overflow-auto rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-muted)] p-3 font-mono text-xs text-[var(--color-text-secondary)]">
            {activeSnippet || "加载中..."}
          </pre>
        </div>
      </div>
    </Modal>
  );
}
