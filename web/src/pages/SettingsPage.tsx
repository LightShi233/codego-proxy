import { useEffect, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Card, PageHeader } from '@/components/ui/Card';
import { api, type Settings } from '@/lib/api';
import { useToast } from '@/hooks/useToast';
import { Copy, Eye, EyeOff, Save } from 'lucide-react';

interface Draft {
  host: string;
  port: string;
  upstreamBase: string;
  proxyKey: string;
  egress: string;
  upstreamTimeout: string;
  apiKey: string;
}

function toDraft(s: Settings): Draft {
  return {
    host: s.host,
    port: String(s.port),
    upstreamBase: s.upstreamBase,
    proxyKey: s.proxyKey,
    egress: s.egress,
    upstreamTimeout: s.upstreamTimeout,
    apiKey: '',
  };
}

export function SettingsPage() {
  const { showToast } = useToast();
  const [draft, setDraft] = useState<Draft | null>(null);
  const [apiKeySet, setApiKeySet] = useState(false);
  const [showKey, setShowKey] = useState(false);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    api
      .getSettings()
      .then((s) => {
        setDraft(toDraft(s));
        setApiKeySet(s.apiKeySet);
      })
      .catch((e) => showToast(String(e.message || e), 'error'));
  }, [showToast]);

  if (!draft) return null;

  const set = (patch: Partial<Draft>) => setDraft((d) => (d ? { ...d, ...patch } : d));

  const save = async () => {
    setSaving(true);
    try {
      const saved = await api.saveSettings({
        host: draft.host,
        port: Number(draft.port) || 0,
        upstreamBase: draft.upstreamBase,
        proxyKey: draft.proxyKey,
        egress: draft.egress,
        upstreamTimeout: draft.upstreamTimeout,
        ...(draft.apiKey ? { apiKey: draft.apiKey } : {}),
      });
      setDraft(toDraft(saved));
      setApiKeySet(saved.apiKeySet);
      showToast('已保存', 'success');
    } catch (e) {
      showToast(String((e as Error).message || e), 'error');
    } finally {
      setSaving(false);
    }
  };

  const clearKey = async () => {
    setSaving(true);
    try {
      const saved = await api.saveSettings({ clearApiKey: true });
      setApiKeySet(saved.apiKeySet);
      showToast('已清除 API Key', 'success');
    } catch (e) {
      showToast(String((e as Error).message || e), 'error');
    } finally {
      setSaving(false);
    }
  };

  const proxyURL = `http://${draft.host}:${draft.port}/v1`;
  const copy = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      showToast('已复制', 'success');
    } catch {
      showToast('复制失败', 'error');
    }
  };

  return (
    <div className="flex flex-col gap-5">
      <PageHeader
        title="配置"
        subtitle="修改即落盘到 qgp-config.json，无需重启。环境变量只在首次启动时作为初始值。"
        actions={
          <Button variant="primary" onClick={save} disabled={saving}>
            <Save className="w-3.5 h-3.5" /> {saving ? '保存中…' : '保存'}
          </Button>
        }
      />

      <Card className="p-5 flex flex-col gap-4">
        <h2 className="ds-heading text-[16px] text-[var(--fg)] m-0">上游</h2>
        <Field label="OpenCode Go API Key" hint={apiKeySet ? '已保存，留空则保持不变' : '尚未配置'}>
          <div className="flex gap-2">
            <input
              className="ds-input text-sm px-3 py-2 flex-1 min-w-0"
              type={showKey ? 'text' : 'password'}
              placeholder={apiKeySet ? '••••••••（留空保持不变）' : 'oc_sk_...'}
              value={draft.apiKey}
              onChange={(e) => set({ apiKey: e.target.value })}
              autoComplete="off"
              spellCheck={false}
            />
            <Button variant="subtle" onClick={() => setShowKey((v) => !v)}>
              {showKey ? <EyeOff className="w-3.5 h-3.5" /> : <Eye className="w-3.5 h-3.5" />}
            </Button>
            {apiKeySet && (
              <Button variant="danger" onClick={clearKey} disabled={saving}>
                清除
              </Button>
            )}
          </div>
        </Field>

        <Field label="网关地址" hint="Go 订阅为 https://opencode.ai/inference/go">
          <input
            className="ds-input text-sm px-3 py-2 w-full ds-mono"
            value={draft.upstreamBase}
            onChange={(e) => set({ upstreamBase: e.target.value })}
            spellCheck={false}
          />
        </Field>

        <Field label="请求超时" hint="Go duration，例如 30m / 90s">
          <input
            className="ds-input text-sm px-3 py-2 w-full ds-mono"
            value={draft.upstreamTimeout}
            onChange={(e) => set({ upstreamTimeout: e.target.value })}
            spellCheck={false}
          />
        </Field>
      </Card>

      <Card className="p-5 flex flex-col gap-4">
        <h2 className="ds-heading text-[16px] text-[var(--fg)] m-0">本地入口</h2>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <Field label="监听地址" hint="修改后需重启进程生效">
            <input
              className="ds-input text-sm px-3 py-2 w-full ds-mono"
              value={draft.host}
              onChange={(e) => set({ host: e.target.value })}
              spellCheck={false}
            />
          </Field>
          <Field label="端口" hint="修改后需重启进程生效">
            <input
              className="ds-input text-sm px-3 py-2 w-full ds-mono"
              value={draft.port}
              onChange={(e) => set({ port: e.target.value.replace(/[^0-9]/g, '') })}
              inputMode="numeric"
            />
          </Field>
        </div>

        <Field label="本地访问密钥（可选）" hint="留空则客户端 Bearer 直接作为上游 Key 透传">
          <input
            className="ds-input text-sm px-3 py-2 w-full ds-mono"
            placeholder="留空 = 不校验"
            value={draft.proxyKey}
            onChange={(e) => set({ proxyKey: e.target.value })}
            spellCheck={false}
            autoComplete="off"
          />
        </Field>

        <Field label="出口代理（可选）" hint="http(s):// 或 socks5(h)://">
          <input
            className="ds-input text-sm px-3 py-2 w-full ds-mono"
            placeholder="socks5h://127.0.0.1:7890"
            value={draft.egress}
            onChange={(e) => set({ egress: e.target.value })}
            spellCheck={false}
          />
        </Field>
      </Card>

      <Card className="p-5">
        <h2 className="ds-heading text-[16px] text-[var(--fg)] m-0 mb-1">接到 Qoder</h2>
        <p className="text-xs text-[var(--fg-2)] m-0 mb-3">
          在 Qoder 添加自定义 provider（OpenAI 兼容），Base URL 填下面这个，模型填网关返回的 id
          （如 <code className="ds-mono">hy3</code>、<code className="ds-mono">deepseek-v4.1-flash</code>）。
        </p>
        <div className="ds-surface-2 flex items-center justify-between gap-2 px-3 py-2">
          <code className="ds-mono text-xs text-[var(--fg)] truncate">{proxyURL}</code>
          <Button variant="ghost" size="xs" onClick={() => copy(proxyURL)}>
            <Copy className="w-3 h-3" /> 复制
          </Button>
        </div>
      </Card>
    </div>
  );
}

function Field({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: React.ReactNode;
}) {
  return (
    <label className="flex flex-col gap-1.5">
      <span className="text-xs font-medium text-[var(--fg)]">{label}</span>
      {children}
      {hint && <span className="text-[11px] text-[var(--fg-3)]">{hint}</span>}
    </label>
  );
}
