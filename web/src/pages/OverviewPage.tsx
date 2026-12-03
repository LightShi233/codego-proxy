import { useCallback, useEffect, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Card, PageHeader, StatCard } from '@/components/ui/Card';
import { StatusBadge } from '@/components/ui/StatusBadge';
import { api, type Quota, type Status } from '@/lib/api';
import { formatTime, shortSession, fmt, resetLabel } from '@/lib/format';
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

      {(status.hasKey || status.usage) && <QuotaCard usage={status.usage} error={status.usageError} />}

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

function QuotaCard({ usage, error }: { usage?: Quota; error?: string }) {
  const rows = [
    { key: 'rolling' as const, label: '5 小时限额' },
    { key: 'weekly' as const, label: '周限额' },
    { key: 'monthly' as const, label: '月限额' },
  ];
  return (
    <Card className="p-4 flex flex-col gap-3">
      <div className="flex items-center justify-between gap-2">
        <h2 className="ds-heading text-[15px] text-[var(--fg)] m-0">限额</h2>
        <span className="text-[11px] text-[var(--fg-3)]">来自网关 /v1/usage，每分钟刷新</span>
      </div>
      {error && <div className="text-[11px] text-[var(--warn)]">限额读取失败：{error}</div>}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        {rows.map(({ key, label }) => {
          const w = usage?.[key];
          const pct = w ? Math.max(0, Math.min(100, w.percent)) : 0;
          const tone = !w
            ? 'var(--fg-3)'
            : pct >= 90
              ? 'var(--err)'
              : pct >= 70
                ? 'var(--warn)'
                : 'var(--ok)';
          return (
            <div key={key} className="flex flex-col gap-1.5">
              <div className="flex items-baseline justify-between gap-2">
                <span className="text-xs text-[var(--fg-2)]">{label}</span>
                <span className="ds-mono text-sm text-[var(--fg)]">{w ? `${Math.round(pct)}%` : '—'}</span>
              </div>
              <div className="h-1.5 rounded-full bg-[var(--surface-2)] overflow-hidden">
                <div
                  className="h-full rounded-full transition-all"
                  style={{ width: `${pct}%`, background: tone }}
                />
              </div>
              <div className="text-[10px] text-[var(--fg-3)]">
                {w
                  ? (w.status && w.status !== 'ok' ? `${w.status} · ` : '') + resetLabel(w.resetsAt)
                  : '不可用'}
              </div>
            </div>
          );
        })}
      </div>
    </Card>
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
