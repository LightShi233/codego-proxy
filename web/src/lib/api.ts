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
  checkedAt: number;
}

export interface ModelItem {
  id: string;
  name?: string;
  type?: string;
  modalities?: { input?: string[]; output?: string[] };
  limit?: { context: number; output: number };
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
};
