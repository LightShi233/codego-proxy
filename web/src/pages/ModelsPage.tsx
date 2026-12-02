import { useCallback, useEffect, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Card, PageHeader } from '@/components/ui/Card';
import { StatusBadge } from '@/components/ui/StatusBadge';
import { api, type ModelItem } from '@/lib/api';
import { RefreshCw } from 'lucide-react';

function isVision(m: ModelItem): boolean {
  return (m.modalities?.input ?? []).some((s) => s.startsWith('image'));
}

function fmtNum(n?: number): string {
  if (!n) return '—';
  if (n >= 1_000_000) return `${Math.round(n / 100_000) / 10}M`;
  if (n >= 1_000) return `${Math.round(n / 100) / 10}K`;
  return String(n);
}

export function ModelsPage() {
  const [models, setModels] = useState<ModelItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setErr('');
    try {
      setModels((await api.getModels()).data);
    } catch (e) {
      setErr(String((e as Error).message || e));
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
        title="模型"
        subtitle="来自网关的实时模型目录。填进 Qoder 的模型名就是这里的 id。"
        actions={
          <Button variant="ghost" onClick={load} disabled={loading}>
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} /> 刷新
          </Button>
        }
      />

      {err && (
        <Card className="p-4 text-xs text-[var(--err)]">读取失败：{err}（若网关需要 Key，请先在配置页填好）</Card>
      )}

      <Card className="p-0 overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-xs">
            <thead>
              <tr className="text-[var(--fg-3)] text-left">
                <th className="px-4 py-2 font-normal">模型 ID</th>
                <th className="px-4 py-2 font-normal">类型</th>
                <th className="px-4 py-2 font-normal">视觉</th>
                <th className="px-4 py-2 font-normal">上下文</th>
                <th className="px-4 py-2 font-normal">输出上限</th>
              </tr>
            </thead>
            <tbody>
              {models.map((m) => (
                <tr key={m.id} className="border-t border-[var(--border)]">
                  <td className="px-4 py-2 ds-mono text-[var(--fg)]">{m.id}</td>
                  <td className="px-4 py-2 text-[var(--fg-2)]">{m.type || 'chat'}</td>
                  <td className="px-4 py-2">
                    {isVision(m) ? (
                      <StatusBadge tone="ok">image</StatusBadge>
                    ) : (
                      <span className="text-[var(--fg-3)]">—</span>
                    )}
                  </td>
                  <td className="px-4 py-2 ds-mono text-[var(--fg-2)]">{fmtNum(m.limit?.context)}</td>
                  <td className="px-4 py-2 ds-mono text-[var(--fg-2)]">{fmtNum(m.limit?.output)}</td>
                </tr>
              ))}
              {models.length === 0 && !loading && !err && (
                <tr>
                  <td colSpan={5} className="px-4 py-10 text-center text-[var(--fg-3)]">
                    没有模型
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  );
}
