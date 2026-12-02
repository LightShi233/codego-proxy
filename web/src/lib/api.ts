export interface Settings {
  host: string;
  port: number;
  upstreamBase: string;
  proxyKey: string;
  egress: string;
  upstreamTimeout: string;
  apiKeySet: boolean;
}

export interface LogEntry {
  at: string;
  model: string;
  session: string;
  status: number;
  stream: boolean;
  error?: string;
}

export interface Status {
  upstream: string;
  host: string;
  port: number;
  hasKey: boolean;
  egress: string;
  timeout: string;
  logs: LogEntry[];
  checkedAt: number;
}

export interface ModelLimit {
  context: number;
  output: number;
}

export interface ModelItem {
  id: string;
  name?: string;
  type?: string;
  modalities?: { input?: string[]; output?: string[] };
  limit?: ModelLimit;
}

const BASE = '';

async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(BASE + path, {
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

export const api = {
  getStatus: () => req<Status>('/api/status'),
  getSettings: () => req<Settings>('/api/settings'),
  saveSettings: (patch: Partial<Settings> & { clearApiKey?: boolean; apiKey?: string }) =>
    req<Settings>('/api/settings', { method: 'PUT', body: JSON.stringify(patch) }),
  getLogs: () => req<{ logs: LogEntry[] }>('/api/logs'),
  getModels: () => req<{ data: ModelItem[] }>('/v1/models'),
};
