export interface AutomationMCPClientStatus {
  id: string;
  name: string;
  configPath: string;
  detected: boolean;
  configured: boolean;
  currentCommand?: string;
  matches: boolean;
}

export interface AutomationMCPStatus {
  binaryReady: boolean;
  binaryPath: string;
  bundledBinaryPath?: string;
  launchBaseUrl: string;
  apiAuthEnabled: boolean;
  apiAuthHeader: string;
  snippetJson: string;
  snippetToml: string;
  clients: AutomationMCPClientStatus[];
}

export interface AutomationMCPInstallClientResult {
  id: string;
  name: string;
  configPath: string;
  ok: boolean;
  message: string;
}

export interface AutomationMCPInstallResult {
  ok: boolean;
  binaryPath: string;
  message: string;
  results: AutomationMCPInstallClientResult[];
  status: AutomationMCPStatus;
}

const getAppBindings = async () => {
  const win = typeof window !== "undefined" ? (window as any)?.go?.main?.App : null;
  try {
    const mod = await import("../../wailsjs/go/main/App");
    return { ...win, ...mod };
  } catch {
    return win;
  }
};

export async function fetchAutomationMCPStatus(): Promise<AutomationMCPStatus> {
  const bindings: any = await getAppBindings();
  if (!bindings?.AutomationMCPGetStatus) {
    throw new Error("当前环境不支持 AI MCP 一键配置接口");
  }
  return await bindings.AutomationMCPGetStatus();
}

export async function installAutomationMCPClients(
  clientIds: string[],
): Promise<AutomationMCPInstallResult> {
  const bindings: any = await getAppBindings();
  if (!bindings?.AutomationMCPInstallClients) {
    throw new Error("当前环境不支持 AI MCP 一键配置接口");
  }
  return await bindings.AutomationMCPInstallClients(clientIds);
}
