export type TabId = 'overview' | 'settings' | 'logs' | 'models';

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
