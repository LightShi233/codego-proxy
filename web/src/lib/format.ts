export type TabId = 'overview' | 'settings' | 'logs' | 'models' | 'qoder' | 'dsh';

export async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return false;
  }
}

export function formatTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleTimeString('zh-CN', { hour12: false });
}

export function shortSession(value: string): string {
  if (!value) return '—';
  return value.length > 18 ? value.slice(0, 14) + '…' : value;
}

export function fmt(n?: number): string {
  if (!n) return '0';
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}K`;
  return String(n);
}

export function resetLabel(iso?: string): string {
  if (!iso) return '';
  const t = new Date(iso).getTime();
  if (Number.isNaN(t)) return iso;
  const diff = t - Date.now();
  if (diff <= 0) return '即将重置';
  const hours = diff / 3_600_000;
  if (hours < 1) return `${Math.max(1, Math.round(diff / 60_000))} 分钟后重置`;
  if (hours < 48) return `${Math.round(hours)} 小时后重置`;
  const d = new Date(iso);
  return `${d.getMonth() + 1} 月 ${d.getDate()} 日重置`;
}
