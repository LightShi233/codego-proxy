import { useCallback, useEffect, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Card, PageHeader, StatCard } from '@/components/ui/Card';
import { StatusBadge } from '@/components/ui/StatusBadge';
import { api, type Status } from '@/lib/api';
import { formatTime, shortSession, fmt } from '@/lib/format';
import { RefreshCw } from 'lucide-react';

export function OverviewPage({ onGoto }: { onGoto: (tab: 'settings' | 'logs') => void }) {
  const [status, setStatus] = useState<Status | null>(null);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setStatus(await api.getStatus());
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
    const t = setInterval(() => void load(), 5000);
    return () => clearInterval(t);
  }, [load]);

  if (!status) return null;
  const ok = status.logs.filter((l) => l.status >= 200 && l.status < 400).length;
  const bad = status.logs.filter((l) => l.status === 0 || l.status >= 400).length;

  return (
    <div className="flex flex-col gap-5">
      <PageHeader
        title="概览"
        subtitle="本地转发状态与最近的请求。"
        actions={
          <Button variant="ghost" onClick={load} disabled={loading}>
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} /> 刷新
          </Button>
        }
      />

      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
        <StatCard
          label="上游"
          value={status.hasKey ? '已配置' : '无 Key'}
          badge={
            <StatusBadge tone={status.hasKey ? 'ok' : 'warn'} dot>
              {status.hasKey ? 'ready' : 'setup'}
            </StatusBadge>
          }
        />
        <StatCard
          label="缓存命中率"
          value={status.totals.prompt > 0 ? `${status.totals.cacheHitPct.toFixed(1)}%` : '—'}
          sub={status.totals.prompt > 0 ? `${fmt(status.totals.cached)}/${fmt(status.totals.prompt)}` : undefined}
          title="已缓存 prompt token / 总 prompt token"
        />
        <StatCard label="成功请求" value={ok} />
        <StatCard label="失败请求" value={bad} />
      </div>

      {!status.hasKey && (
        <Card className="p-4 flex items-center justify-between gap-3">
          <div className="text-sm text-[var(--fg)]">还没有配置上游 API Key，转发会被上游拒绝。</div>
          <Button variant="primary" size="sm" onClick={() => onGoto('settings')}>
            去配置
          </Button>
        </Card>
      )}

      <Card className="p-0 overflow-hidden">
        <div className="flex items-center justify-between px-4 py-3 border-b border-[var(--border)]">
          <h2 className="ds-heading text-[15px] text-[var(--fg)] m-0">最近请求</h2>
          <Button variant="ghost" size="xs" onClick={() => onGoto('logs')}>
            全部日志
          </Button>
        </div>
        <RecentTable logs={status.logs.slice(0, 8)} />
      </Card>

      <div className="text-[11px] text-[var(--fg-3)] ds-mono">
        {status.upstream} · 超时 {status.timeout} · 出口 {status.egress || '直连'} · 更新于{' '}
        {formatTime(new Date(status.checkedAt).toISOString())}
      </div>
    </div>
  );
}

export function RecentTable({ logs }: { logs: Status['logs'] }) {
  if (logs.length === 0) {
    return <div className="px-4 py-8 text-center text-xs text-[var(--fg-3)]">还没有请求</div>;
  }
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-xs ds-mono">
        <thead>
          <tr className="text-[var(--fg-3)] text-left">
            <th className="px-4 py-2 font-normal">时间</th>
            <th className="px-4 py-2 font-normal">模型</th>
            <th className="px-4 py-2 font-normal">会话</th>
            <th className="px-4 py-2 font-normal">缓存</th>
            <th className="px-4 py-2 font-normal">状态</th>
          </tr>
        </thead>
        <tbody>
          {logs.map((l, i) => (
            <tr key={i} className="border-t border-[var(--border)] text-[var(--fg-2)]">
              <td className="px-4 py-2 whitespace-nowrap">{formatTime(l.at)}</td>
              <td className="px-4 py-2 text-[var(--fg)]">{l.model || '—'}</td>
              <td className="px-4 py-2">{shortSession(l.session)}</td>
              <td className="px-4 py-2 text-[var(--fg-3)]">
                {l.hasUsage ? `${fmt(l.usage.cachedTokens)}/${fmt(l.usage.promptTokens)}` : '—'}
              </td>
              <td className="px-4 py-2">
                <StatusBadge tone={l.status === 0 || l.status >= 400 ? 'err' : 'ok'}>
                  {l.status === 0 ? 'ERR' : l.status}
                </StatusBadge>
                {l.stream && <span className="ml-1.5 text-[var(--fg-3)]">SSE</span>}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
