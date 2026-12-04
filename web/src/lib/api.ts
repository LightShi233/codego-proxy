export interface SettingsView {
  host: string;
  port: number;
  upstreamBase: string;
  egress: string;
  upstreamTimeout: string;
  proxyKey: string;
  apiKeySet: boolean;
  proxyKeySet: boolean;
  locked: boolean;
}

export interface LogEntry {
  at: string;
  model: string;
  session: string;
  status: number;
  stream: boolean;
  error?: string;
  usage: { promptTokens: number; completionTokens: number; cachedTokens: number; cacheWrite: number };
  hasUsage: boolean;
}

export interface Totals {
  requests: number;
  prompt: number;
  cached: number;
  completion: number;
  cacheHitPct: number;
}

export interface QuotaWindow {
  percent: number;
  status: string;
  resetsAt: string;
}

export interface Quota {
  rolling?: QuotaWindow;
  weekly?: QuotaWindow;
  monthly?: QuotaWindow;
}

export interface Status {
  upstream: string;
  host: string;
  port: number;
  hasKey: boolean;
  locked: boolean;
  egress: string;
  timeout: string;
  logs: LogEntry[];
  totals: Totals;
  usage?: Quota;
  usageError?: string;
  checkedAt: number;
}

export interface ModelItem {
  id: string;
  name?: string;
  type?: string;
  modalities?: { input?: string[]; output?: string[] };
  capabilities?: { reasoning?: { supported?: boolean; effort?: string[] } };
  limit?: { context: number; output: number };
}

export interface QoderTarget {
  flavor: string;
  dir: string;
  settingsPath: string;
  exists: boolean;
  lastModified: number;
  providerCount: number;
  shimProviderId?: string;
}

export interface QoderTargets {
  baseUrl: string;
  locked: boolean;
  proxyKeySet: boolean;
  targets: QoderTarget[];
}

export interface QoderApplyResult {
  result: {
    settingsPath: string;
    providerId: string;
    models: number;
    backupPath?: string;
    created: boolean;
    updated: boolean;
  };
  hint: string;
}

export interface DshTarget {
  home: string;
  patchPath: string;
  exists: boolean;
  profiles: string[];
  managed: boolean;
}

export interface DshTargets {
  baseUrl: string;
  locked: boolean;
  proxyKeySet: boolean;
  targets: DshTarget[];
}

export interface DshApplyResult {
  result: {
    patchPath: string;
    backupPath?: string;
    models: number;
    created: boolean;
    updated: boolean;
  };
  hint: string;
}

async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    headers: { 'Content-Type': 'application/json' },
    ...init,
  });
  const text = await res.text();
  let data: unknown = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    data = text;
  }
  if (!res.ok) {
    const msg =
      (data as { error?: { message?: string } } | null)?.error?.message ??
      (typeof data === 'string' ? data : res.statusText);
    throw new Error(msg || `HTTP ${res.status}`);
  }
  return data as T;
}

export interface SettingsPatch {
  host?: string;
  port?: number;
  upstreamBase?: string;
  proxyKey?: string;
  egress?: string;
  upstreamTimeout?: string;
  apiKey?: string;
  clearApiKey?: boolean;
  pin?: string;
  pin2?: string;
}

export const api = {
  getStatus: () => req<Status>('/api/status'),
  getSettings: () => req<SettingsView>('/api/settings'),
  saveSettings: (patch: SettingsPatch) =>
    req<SettingsView>('/api/settings', { method: 'PUT', body: JSON.stringify(patch) }),
  unlock: (pin: string) =>
    req<SettingsView>('/api/unlock', { method: 'POST', body: JSON.stringify({ pin }) }),
  regenerateKey: () => req<SettingsView>('/api/regenerate-key', { method: 'POST' }),
  getLogs: () => req<{ logs: LogEntry[] }>('/api/logs'),
  getModels: () => req<{ data: ModelItem[] }>('/v1/models'),
  getQoderTargets: () => req<QoderTargets>('/api/qoder/targets'),
  applyQoder: (body: { dir: string; displayName: string; defaultModel: string; models: string[] }) =>
    req<QoderApplyResult>('/api/qoder/apply', { method: 'POST', body: JSON.stringify(body) }),
  getDshTargets: () => req<DshTargets>('/api/dsh/targets'),
  applyDsh: (body: { dir: string; displayName: string; models: string[] }) =>
    req<DshApplyResult>('/api/dsh/apply', { method: 'POST', body: JSON.stringify(body) }),
};
