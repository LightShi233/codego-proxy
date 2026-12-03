import { useCallback, useEffect, useMemo, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Card, PageHeader } from '@/components/ui/Card';
import { StatusBadge } from '@/components/ui/StatusBadge';
import { api, type ModelItem, type QoderApplyResult, type QoderTargets } from '@/lib/api';
import { useToast } from '@/hooks/useToast';
import { fmt } from '@/lib/format';
import { Check, Plug, RefreshCw, Search, ShieldAlert } from 'lucide-react';

const QODER_EFFORTS = ['low', 'medium', 'high', 'xhigh', 'max'];

function isVision(m: ModelItem): boolean {
  return (m.modalities?.input ?? []).some((s) => s.startsWith('image'));
}

function isChat(m: ModelItem): boolean {
  return !m.type || m.type === 'chat';
}

function efforts(m: ModelItem): string[] {
  if (!m.capabilities?.reasoning?.supported) return [];
  return QODER_EFFORTS.filter((level) => (m.capabilities?.reasoning?.effort ?? []).includes(level));
}

export function QoderPage() {
  const { showToast } = useToast();
  const [info, setInfo] = useState<QoderTargets | null>(null);
  const [models, setModels] = useState<ModelItem[]>([]);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [dir, setDir] = useState('');
  const [displayName, setDisplayName] = useState('OpenCode Go');
  const [defaultModel, setDefaultModel] = useState('');
  const [query, setQuery] = useState('');
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [applied, setApplied] = useState<QoderApplyResult | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setErr('');
    try {
      const [targets, catalog] = await Promise.all([
        api.getQoderTargets(),
        api.getModels().catch(() => null),
      ]);
      setInfo(targets);
      setDir((prev) => prev || targets.targets[0]?.dir || '');
      if (catalog) {
        const chatModels = catalog.data.filter(isChat);
        setModels(chatModels);
        setSelected(new Set(chatModels.map((m) => m.id)));
        setDefaultModel((prev) => prev || chatModels[0]?.id || '');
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
      if (!next.has(defaultModel)) setDefaultModel(next.values().next().value ?? '');
      return next;
    });
  };

  const selectAll = (on: boolean) => {
    if (on) {
      setSelected(new Set(models.map((m) => m.id)));
      if (!defaultModel && models[0]) setDefaultModel(models[0].id);
    } else {
      setSelected(new Set());
      setDefaultModel('');
    }
  };

  const apply = async () => {
    if (!dir) {
      showToast('请选择一个 Qoder 配置目录', 'error');
      return;
    }
    if (selected.size === 0) {
      showToast('至少选择一个模型', 'error');
      return;
    }
    setBusy(true);
    setApplied(null);
    try {
      const res = await api.applyQoder({
        dir,
        displayName,
        defaultModel,
        models: [...selected],
      });
      setApplied(res);
      showToast('已写入 Qoder 配置', 'success');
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
        title="Qoder 接入"
        subtitle="把本 shim 直接写进 Qoder 的自定义 provider：Base URL、本地密钥、模型能力一次填好。"
        actions={
          <Button variant="ghost" onClick={load} disabled={loading}>
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} /> 刷新
          </Button>
        }
      />

      {(locked || noKey) && (
        <Card className="p-4 flex items-start gap-3">
          <ShieldAlert className="w-4 h-4 mt-0.5 text-[var(--warn)] shrink-0" />
          <div className="text-xs text-[var(--fg-2)] leading-relaxed">
            {locked
              ? '配置处于锁定状态。请先到「配置」页输入 PIN 解锁，再回来写入。'
              : '尚未生成本地访问密钥。请先在「配置」页设置 PIN，系统会自动生成 qgp_ 密钥。'}
          </div>
        </Card>
      )}

      {err && <Card className="p-4 text-xs text-[var(--err)]">{err}</Card>}

      <Card className="p-5 flex flex-col gap-3">
        <h2 className="ds-heading text-[16px] text-[var(--fg)] m-0">1. 选择 Qoder 安装</h2>
        <p className="text-xs text-[var(--fg-2)] m-0">
          Qoder 把自定义 provider 明文存在全局 settings.json 中。CN 版与国际版互不相通，默认选中已接入本 shim
          或最近修改的那个。
        </p>
        {targets.length === 0 ? (
          <div className="rounded-[var(--radius)] border border-dashed border-[var(--border-strong)] px-4 py-6 text-xs text-[var(--fg-3)] leading-relaxed">
            没有找到 Qoder 配置目录。预期位置：
            <div className="ds-mono mt-1">~/.qoder-cn/settings.json（Qoder CN）</div>
            <div className="ds-mono">~/.qoder/settings.json（Qoder 国际版）</div>
            也支持 QODERCN_CONFIG_DIR / QODER_CONFIG_DIR 覆盖。
          </div>
        ) : (
          <div className="flex flex-col gap-2">
            {targets.map((t) => {
              const active = t.dir === dir;
              return (
                <button
                  key={t.dir}
                  type="button"
                  onClick={() => setDir(t.dir)}
                  className={[
                    'w-full text-left px-3 py-2.5 rounded-[var(--radius-sm)] border transition-colors cursor-pointer',
                    active
                      ? 'border-[var(--accent)] bg-[var(--surface-2)]'
                      : 'border-[var(--border)] hover:bg-[var(--surface-hover)]',
                  ].join(' ')}
                >
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="text-sm font-medium text-[var(--fg)]">{t.flavor}</span>
                    {t.shimProviderId && <StatusBadge tone="ok">已接入本 shim</StatusBadge>}
                    {!t.exists && <StatusBadge tone="warn">尚无 settings.json</StatusBadge>}
                    {t.exists && <StatusBadge tone="neutral">{t.providerCount} 个 provider</StatusBadge>}
                  </div>
                  <div className="ds-mono text-[11px] text-[var(--fg-3)] mt-1 break-all">{t.settingsPath}</div>
                </button>
              );
            })}
          </div>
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
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <label className="flex flex-col gap-1.5">
            <span className="text-xs font-medium text-[var(--fg)]">Provider 名称</span>
            <input
              className="ds-input text-sm px-3 py-2 w-full"
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
              maxLength={80}
            />
          </label>
          <label className="flex flex-col gap-1.5">
            <span className="text-xs font-medium text-[var(--fg)]">默认模型</span>
            <select
              className="ds-input text-sm px-3 py-2 w-full ds-mono cursor-pointer"
              value={selected.has(defaultModel) ? defaultModel : ''}
              onChange={(e) => setDefaultModel(e.target.value)}
            >
              <option value="">（第一个已选模型）</option>
              {models
                .filter((m) => selected.has(m.id))
                .map((m) => (
                  <option key={m.id} value={m.id}>
                    {m.id}
                  </option>
                ))}
            </select>
          </label>
        </div>
        <div className="flex items-start gap-2 text-[11px] text-[var(--fg-3)] leading-relaxed">
          <Plug className="w-3.5 h-3.5 mt-0.5 shrink-0" />
          <span>
            写入前建议先退出 Qoder：运行中的 Qoder 可能用内存里的旧配置覆盖该文件。写入后重启 Qoder，模型列表才会刷新。
            本 shim 的本地密钥会明文写进 Qoder 设置（Qoder 本身不加密）；上游 OpenCode Key 仍只以密文保存在本 shim 中。
          </span>
        </div>
        <div>
          <Button
            variant="primary"
            onClick={apply}
            disabled={busy || locked || noKey || targets.length === 0 || selected.size === 0}
          >
            <Check className="w-3.5 h-3.5" /> {busy ? '写入中…' : '写入 Qoder 配置'}
          </Button>
        </div>

        {applied && (
          <div className="ds-surface-2 p-3 flex flex-col gap-1.5 text-xs">
            <div className="flex items-center gap-2">
              <StatusBadge tone="ok" dot>
                已写入
              </StatusBadge>
              <span className="text-[var(--fg-2)]">
                {applied.result.updated ? '更新已有 provider' : '新增 provider'} · {applied.result.models} 个模型
              </span>
            </div>
            <div className="ds-mono text-[11px] text-[var(--fg-3)] break-all">
              {applied.result.settingsPath}
            </div>
            <div className="ds-mono text-[11px] text-[var(--fg-3)] break-all">
              providerId: {applied.result.providerId}
            </div>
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
