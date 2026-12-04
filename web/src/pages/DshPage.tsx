import { useCallback, useEffect, useMemo, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Card, PageHeader } from '@/components/ui/Card';
import { StatusBadge } from '@/components/ui/StatusBadge';
import { api, type DshApplyResult, type DshTargets, type ModelItem } from '@/lib/api';
import { useToast } from '@/hooks/useToast';
import { fmt } from '@/lib/format';
import { AlertTriangle, Check, RefreshCw, Search, ShieldAlert, SquareTerminal } from 'lucide-react';

const DSH_EFFORTS = ['low', 'medium', 'high', 'xhigh', 'max'];

function isVision(m: ModelItem): boolean {
  return (m.modalities?.input ?? []).some((s) => s.startsWith('image'));
}

function isChat(m: ModelItem): boolean {
  return !m.type || m.type === 'chat';
}

function efforts(m: ModelItem): string[] {
  if (!m.capabilities?.reasoning?.supported) return [];
  return DSH_EFFORTS.filter((level) => (m.capabilities?.reasoning?.effort ?? []).includes(level));
}

export function DshPage() {
  const { showToast } = useToast();
  const [info, setInfo] = useState<DshTargets | null>(null);
  const [models, setModels] = useState<ModelItem[]>([]);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [dir, setDir] = useState('');
  const [displayName, setDisplayName] = useState('OpenCode Go');
  const [query, setQuery] = useState('');
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [applied, setApplied] = useState<DshApplyResult | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setErr('');
    try {
      const [targets, catalog] = await Promise.all([
        api.getDshTargets(),
        api.getModels().catch(() => null),
      ]);
      setInfo(targets);
      setDir((prev) => prev || targets.targets[0]?.home || '');
      if (catalog) {
        const chatModels = catalog.data.filter(isChat);
        setModels(chatModels);
        setSelected(new Set(chatModels.map((m) => m.id)));
      } else {
        setErr('网关模型目录读取失败：请先在「配置」页填好 API Key，并确认网关地址。');
      }
    } catch (e) {
      setErr(String((e as Error).message || e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return models;
    return models.filter(
      (m) => m.id.toLowerCase().includes(q) || (m.name ?? '').toLowerCase().includes(q),
    );
  }, [models, query]);

  const toggle = (id: string) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const selectAll = (on: boolean) => {
    setSelected(on ? new Set(models.map((m) => m.id)) : new Set());
  };

  const apply = async () => {
    if (!dir) {
      showToast('没有检测到 dsh 配置目录', 'error');
      return;
    }
    if (selected.size === 0) {
      showToast('至少选择一个模型', 'error');
      return;
    }
    setBusy(true);
    setApplied(null);
    try {
      const res = await api.applyDsh({ dir, displayName, models: [...selected] });
      setApplied(res);
      showToast('已写入 dsh 配置', 'success');
    } catch (e) {
      showToast(String((e as Error).message || e), 'error');
    } finally {
      setBusy(false);
    }
  };

  const locked = info?.locked ?? false;
  const noKey = info !== null && !info.proxyKeySet;
  const targets = info?.targets ?? [];

  return (
    <div className="flex flex-col gap-5">
      <PageHeader
        title="dsh 接入"
        subtitle="把本 shim 写进 DeepSeek Harness 的 home patch，作为一个 OpenAI 兼容 provider。"
        actions={
          <Button variant="ghost" onClick={load} disabled={loading}>
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} /> 刷新
          </Button>
        }
      />

      <Card className="p-4 flex items-start gap-3">
        <AlertTriangle className="w-4 h-4 mt-0.5 shrink-0 text-[var(--warn)]" />
        <div className="text-xs text-[var(--fg-2)] leading-relaxed">
          <span className="text-[var(--fg)] font-medium">dsh 的配置是明文 YAML，谨慎使用：</span>
          本地访问密钥会以 <span className="ds-mono">Authorization: Bearer qgp_...</span> 明文写进
          <span className="ds-mono"> $DSH_HOME/cordis.patch.yml</span>。上游 OpenCode Key 仍只以 PIN
          加密的密文保存在本 shim，不会写进 dsh。任何能读该文件的程序都能拿到本地密钥。
        </div>
      </Card>

      {(locked || noKey) && (
        <Card className="p-4 flex items-start gap-3">
          <ShieldAlert className="w-4 h-4 mt-0.5 shrink-0 text-[var(--warn)]" />
          <div className="text-xs text-[var(--fg-2)] leading-relaxed">
            {locked
              ? '配置处于锁定状态。请先到「配置」页输入 PIN 解锁，再回来写入。'
              : '尚未生成本地访问密钥。请先在「配置」页设置 PIN。'}
          </div>
        </Card>
      )}

      {err && <Card className="p-4 text-xs text-[var(--err)]">{err}</Card>}

      <Card className="p-5 flex flex-col gap-3">
        <h2 className="ds-heading text-[16px] text-[var(--fg)] m-0">1. 选择 dsh 安装</h2>
        {targets.length === 0 ? (
          <div className="rounded-[var(--radius)] border border-dashed border-[var(--border-strong)] px-4 py-6 text-xs text-[var(--fg-3)] leading-relaxed">
            没有找到 dsh 配置目录。预期位置：
            <div className="ds-mono mt-1">$DSH_HOME/cordis.patch.yml（默认 ~/.dsh/cordis.patch.yml）</div>
            也可通过 DSH_HOME 指定。
          </div>
        ) : (
          targets.map((t) => {
            const active = t.home === dir;
            return (
              <button
                key={t.home}
                type="button"
                onClick={() => setDir(t.home)}
                className={[
                  'w-full text-left px-3 py-2.5 rounded-[var(--radius-sm)] border transition-colors cursor-pointer',
                  active
                    ? 'border-[var(--accent)] bg-[var(--surface-2)]'
                    : 'border-[var(--border)] hover:bg-[var(--surface-hover)]',
                ].join(' ')}
              >
                <div className="flex items-center gap-2 flex-wrap">
                  <SquareTerminal className="w-4 h-4 text-[var(--fg-2)]" />
                  <span className="text-sm font-medium text-[var(--fg)]">DeepSeek Harness</span>
                  {t.managed && <StatusBadge tone="ok">已接入本 shim</StatusBadge>}
                  {!t.exists && <StatusBadge tone="warn">尚无 cordis.patch.yml</StatusBadge>}
                  {t.profiles.length > 0 && (
                    <StatusBadge tone="neutral">profiles: {t.profiles.join(' / ')}</StatusBadge>
                  )}
                </div>
                <div className="ds-mono text-[11px] text-[var(--fg-3)] mt-1 break-all">{t.patchPath}</div>
              </button>
            );
          })
        )}
      </Card>

      <Card className="p-5 flex flex-col gap-3">
        <div className="flex items-center justify-between gap-2 flex-wrap">
          <h2 className="ds-heading text-[16px] text-[var(--fg)] m-0">2. 选择模型</h2>
          <div className="flex items-center gap-2">
            <span className="text-xs text-[var(--fg-3)]">已选 {selected.size}</span>
            <Button variant="ghost" size="xs" onClick={() => selectAll(true)}>
              全选
            </Button>
            <Button variant="ghost" size="xs" onClick={() => selectAll(false)}>
              清空
            </Button>
          </div>
        </div>
        <div className="relative">
          <Search className="w-3.5 h-3.5 absolute left-2.5 top-1/2 -translate-y-1/2 text-[var(--fg-3)]" />
          <input
            className="ds-input text-xs pl-8 pr-3 py-2 w-full ds-mono"
            placeholder="过滤模型 id 或名称"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            spellCheck={false}
          />
        </div>
        <div className="max-h-[360px] overflow-y-auto border border-[var(--border)] rounded-[var(--radius-sm)] divide-y divide-[var(--border)]">
          {filtered.map((m) => {
            const on = selected.has(m.id);
            const levels = efforts(m);
            return (
              <label
                key={m.id}
                className="flex items-start gap-3 px-3 py-2 cursor-pointer hover:bg-[var(--surface-hover)]"
              >
                <input
                  type="checkbox"
                  className="mt-0.5 accent-[var(--accent)]"
                  checked={on}
                  onChange={() => toggle(m.id)}
                />
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="ds-mono text-xs text-[var(--fg)]">{m.id}</span>
                    {isVision(m) && <StatusBadge tone="info">vision</StatusBadge>}
                    {levels.length > 0 && (
                      <StatusBadge tone="neutral">thinking {levels.join('/')}</StatusBadge>
                    )}
                  </div>
                  <div className="text-[11px] text-[var(--fg-3)] mt-0.5 truncate">
                    {m.name || m.id} · {fmt(m.limit?.context)} ctx · {fmt(m.limit?.output)} out
                  </div>
                </div>
              </label>
            );
          })}
          {filtered.length === 0 && (
            <div className="px-4 py-8 text-center text-xs text-[var(--fg-3)]">没有匹配的模型</div>
          )}
        </div>
      </Card>

      <Card className="p-5 flex flex-col gap-4">
        <h2 className="ds-heading text-[16px] text-[var(--fg)] m-0">3. 写入</h2>
        <label className="flex flex-col gap-1.5 max-w-md">
          <span className="text-xs font-medium text-[var(--fg)]">Provider 名称</span>
          <input
            className="ds-input text-sm px-3 py-2 w-full"
            value={displayName}
            onChange={(e) => setDisplayName(e.target.value)}
            maxLength={80}
          />
        </label>
        <div className="text-[11px] text-[var(--fg-3)] leading-relaxed">
          写入的是机器级的 <span className="ds-mono">$DSH_HOME/cordis.patch.yml</span>，对所有 profile
          生效；重复写入会原地更新同一个 entry。写入后需重启 dsh。思考档位会同时提供
          <span className="ds-mono"> off </span>，对应网关的 <span className="ds-mono">reasoning_effort: none</span>。
        </div>
        <div>
          <Button
            variant="primary"
            onClick={apply}
            disabled={busy || locked || noKey || targets.length === 0 || selected.size === 0}
          >
            <Check className="w-3.5 h-3.5" /> {busy ? '写入中…' : '写入 dsh 配置'}
          </Button>
        </div>

        {applied && (
          <div className="ds-surface-2 p-3 flex flex-col gap-1.5 text-xs">
            <div className="flex items-center gap-2">
              <StatusBadge tone="ok" dot>
                已写入
              </StatusBadge>
              <span className="text-[var(--fg-2)]">
                {applied.result.updated ? '更新已有 entry' : '新增 entry'} · {applied.result.models} 个模型
              </span>
            </div>
            <div className="ds-mono text-[11px] text-[var(--fg-3)] break-all">{applied.result.patchPath}</div>
            {applied.result.backupPath && (
              <div className="ds-mono text-[11px] text-[var(--fg-3)] break-all">
                备份: {applied.result.backupPath}
              </div>
            )}
            <div className="text-[11px] text-[var(--fg-2)] leading-relaxed">{applied.hint}</div>
          </div>
        )}
      </Card>
    </div>
  );
}
