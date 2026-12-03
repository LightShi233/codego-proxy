import { useCallback, useEffect, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Card, PageHeader } from '@/components/ui/Card';
import { api, type LogEntry } from '@/lib/api';
import { formatTime, shortSession, fmt } from '@/lib/format';
import { RefreshCw } from 'lucide-react';

export function LogsPage() {
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setLogs((await api.getLogs()).logs);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div className="flex flex-col gap-5">
      <PageHeader
        title="请求日志"
        subtitle="最近 256 条转发请求，仅保存在内存中。"
        actions={
          <Button variant="ghost" onClick={load} disabled={loading}>
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} /> 刷新
          </Button>
        }
      />

      <Card className="p-0 overflow-hidden">
        {logs.length === 0 ? (
          <div className="px-4 py-12 text-center text-xs text-[var(--fg-3)]">还没有请求</div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-xs ds-mono">
              <thead>
                <tr className="text-[var(--fg-3)] text-left">
                  <th className="px-4 py-2 font-normal">时间</th>
                  <th className="px-4 py-2 font-normal">模型</th>
                  <th className="px-4 py-2 font-normal">会话</th>
                  <th className="px-4 py-2 font-normal">缓存/输入</th>
                  <th className="px-4 py-2 font-normal">输出</th>
                  <th className="px-4 py-2 font-normal">状态</th>
                  <th className="px-4 py-2 font-normal">错误</th>
                </tr>
              </thead>
              <tbody>
                {logs.map((l, i) => (
                  <tr key={i} className="border-t border-[var(--border)] text-[var(--fg-2)] align-top">
                    <td className="px-4 py-2 whitespace-nowrap">{formatTime(l.at)}</td>
                    <td className="px-4 py-2 text-[var(--fg)]">{l.model || '—'}</td>
                    <td className="px-4 py-2">{shortSession(l.session)}</td>
                    <td className="px-4 py-2 text-[var(--fg-3)]">
                      {l.hasUsage ? `${fmt(l.usage.cachedTokens)}/${fmt(l.usage.promptTokens)}` : '—'}
                    </td>
                    <td className="px-4 py-2 text-[var(--fg-3)]">
                      {l.hasUsage ? fmt(l.usage.completionTokens) : '—'}
                    </td>
                    <td className="px-4 py-2">
                      <span
                        className={
                          l.status === 0 || l.status >= 400 ? 'text-[var(--err)]' : 'text-[var(--ok)]'
                        }
                      >
                        {l.status === 0 ? 'ERR' : l.status}
                      </span>
                      {l.stream && <span className="ml-1.5 text-[var(--fg-3)]">SSE</span>}
                    </td>
                    <td className="px-4 py-2 text-[var(--err)] max-w-[320px] break-words">
                      {l.error || ''}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  );
}
