import { useEffect, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Card, PageHeader } from '@/components/ui/Card';
import { api, type SettingsView } from '@/lib/api';
import { useToast } from '@/hooks/useToast';
import { Copy, Eye, EyeOff, Lock, Save, Unlock } from 'lucide-react';

interface Draft {
  host: string;
  port: string;
  upstreamBase: string;
  egress: string;
  upstreamTimeout: string;
  apiKey: string;
}

function toDraft(s: SettingsView): Draft {
  return {
    host: s.host,
    port: String(s.port),
    upstreamBase: s.upstreamBase,
    egress: s.egress,
    upstreamTimeout: s.upstreamTimeout,
    apiKey: '',
  };
}

export function SettingsPage() {
  const { showToast } = useToast();
  const [view, setView] = useState<SettingsView | null>(null);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [showKey, setShowKey] = useState(false);
  const [busy, setBusy] = useState(false);

  // PIN inputs
  const [pin, setPin] = useState('');
  const [pin2, setPin2] = useState('');
  const [unlockPin, setUnlockPin] = useState('');

  const load = async () => {
    const s = await api.getSettings();
    setView(s);
    setDraft(toDraft(s));
  };

  useEffect(() => {
    load().catch((e) => showToast(String((e as Error).message || e), 'error'));
  }, [showToast]);

  if (!view || !draft) return null;
  const set = (patch: Partial<Draft>) => setDraft((d) => (d ? { ...d, ...patch } : d));

  const doUnlock = async () => {
    setBusy(true);
    try {
      const s = await api.unlock(unlockPin);
      setView(s);
      setDraft(toDraft(s));
      setUnlockPin('');
      showToast('已解锁', 'success');
    } catch (e) {
      showToast(String((e as Error).message || e), 'error');
    } finally {
      setBusy(false);
    }
  };

  if (view.locked) {
    return (
      <div className="flex flex-col gap-5">
        <PageHeader title="解锁" subtitle="配置中的密钥已被 PIN 加密，输入 PIN 解锁后才能转发请求。" />
        <Card className="p-5 max-w-md flex flex-col gap-4">
          <label className="flex flex-col gap-1.5">
            <span className="text-xs font-medium text-[var(--fg)] flex items-center gap-1.5">
              <Lock className="w-3.5 h-3.5" /> PIN
            </span>
            <input
              className="ds-input text-sm px-3 py-2 ds-mono"
              type="password"
              value={unlockPin}
              onChange={(e) => setUnlockPin(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && doUnlock()}
              autoComplete="off"
              autoFocus
            />
          </label>
          <Button variant="primary" onClick={doUnlock} disabled={busy || !unlockPin}>
            <Unlock className="w-3.5 h-3.5" /> {busy ? '解锁中…' : '解锁'}
          </Button>
        </Card>
      </div>
    );
  }

  const save = async () => {
    if (pin && pin !== pin2) {
      showToast('两次输入的 PIN 不一致', 'error');
      return;
    }
    setBusy(true);
    try {
      const saved = await api.saveSettings({
        host: draft.host,
        port: Number(draft.port) || 0,
        upstreamBase: draft.upstreamBase,
        egress: draft.egress,
        upstreamTimeout: draft.upstreamTimeout,
        ...(draft.apiKey ? { apiKey: draft.apiKey } : {}),
        ...(pin ? { pin, pin2 } : {}),
      });
      setView(saved);
      setDraft(toDraft(saved));
      setPin('');
      setPin2('');
      showToast('已保存', 'success');
    } catch (e) {
      showToast(String((e as Error).message || e), 'error');
    } finally {
      setBusy(false);
    }
  };

  const clearKey = async () => {
    setBusy(true);
    try {
      const saved = await api.saveSettings({ clearApiKey: true });
      setView(saved);
      showToast('已清除 API Key', 'success');
    } catch (e) {
      showToast(String((e as Error).message || e), 'error');
    } finally {
      setBusy(false);
    }
  };

  const regen = async () => {
    setBusy(true);
    try {
      const saved = await api.regenerateKey();
      setView(saved);
      showToast('已重新生成本地密钥', 'success');
    } catch (e) {
      showToast(String((e as Error).message || e), 'error');
    } finally {
      setBusy(false);
    }
  };

  const copy = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      showToast('已复制', 'success');
    } catch {
      showToast('复制失败', 'error');
    }
  };

  const proxyURL = `http://${draft.host}:${draft.port}/v1`;

  return (
    <div className="flex flex-col gap-5">
      <PageHeader
        title="配置"
        subtitle="修改即落盘。密钥用 PIN 派生密钥加密，PIN 不落盘。"
        actions={
          <Button variant="primary" onClick={save} disabled={busy}>
            <Save className="w-3.5 h-3.5" /> {busy ? '保存中…' : '保存'}
          </Button>
        }
      />

      <Card className="p-5 flex flex-col gap-4">
        <h2 className="ds-heading text-[16px] text-[var(--fg)] m-0">上游</h2>
        <label className="flex flex-col gap-1.5">
          <span className="text-xs font-medium text-[var(--fg)]">OpenCode Go API Key</span>
          <div className="flex gap-2">
            <input
              className="ds-input text-sm px-3 py-2 flex-1 min-w-0"
              type={showKey ? 'text' : 'password'}
              placeholder={view.apiKeySet ? '••••••••（留空保持不变）' : 'oc_sk_...'}
              value={draft.apiKey}
              onChange={(e) => set({ apiKey: e.target.value })}
              autoComplete="off"
              spellCheck={false}
            />
            <Button variant="subtle" onClick={() => setShowKey((v) => !v)}>
              {showKey ? <EyeOff className="w-3.5 h-3.5" /> : <Eye className="w-3.5 h-3.5" />}
            </Button>
            {view.apiKeySet && (
              <Button variant="danger" onClick={clearKey} disabled={busy}>
                清除
              </Button>
            )}
          </div>
          <span className="text-[11px] text-[var(--fg-3)]">
            {view.apiKeySet ? '已加密保存，留空则保持不变' : '尚未配置'}
          </span>
        </label>
        <label className="flex flex-col gap-1.5">
          <span className="text-xs font-medium text-[var(--fg)]">网关地址</span>
          <input
            className="ds-input text-sm px-3 py-2 w-full ds-mono"
            value={draft.upstreamBase}
            onChange={(e) => set({ upstreamBase: e.target.value })}
            spellCheck={false}
          />
          <span className="text-[11px] text-[var(--fg-3)]">Go 订阅为 https://opencode.ai/inference/go</span>
        </label>
        <label className="flex flex-col gap-1.5">
          <span className="text-xs font-medium text-[var(--fg)]">请求超时</span>
          <input
            className="ds-input text-sm px-3 py-2 w-full ds-mono"
            value={draft.upstreamTimeout}
            onChange={(e) => set({ upstreamTimeout: e.target.value })}
            spellCheck={false}
          />
          <span className="text-[11px] text-[var(--fg-3)]">Go duration，例如 30m / 90s</span>
        </label>
      </Card>

      <Card className="p-5 flex flex-col gap-4">
        <h2 className="ds-heading text-[16px] text-[var(--fg)] m-0 flex items-center gap-1.5">
          <Lock className="w-4 h-4" /> 加密 PIN
        </h2>
        <p className="text-xs text-[var(--fg-2)] m-0">
          密钥用 PIN 派生（PBKDF2）的 AES-256-GCM 密钥加密，PIN 本身不落盘。首次配置密钥必须设置 PIN。
        </p>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <label className="flex flex-col gap-1.5">
            <span className="text-xs font-medium text-[var(--fg)]">新 PIN（留空不修改）</span>
            <input
              className="ds-input text-sm px-3 py-2 ds-mono"
              type="password"
              value={pin}
              onChange={(e) => setPin(e.target.value)}
              autoComplete="new-password"
            />
          </label>
          <label className="flex flex-col gap-1.5">
            <span className="text-xs font-medium text-[var(--fg)]">确认 PIN</span>
            <input
              className="ds-input text-sm px-3 py-2 ds-mono"
              type="password"
              value={pin2}
              onChange={(e) => setPin2(e.target.value)}
              autoComplete="new-password"
            />
          </label>
        </div>
      </Card>

      <Card className="p-5 flex flex-col gap-4">
        <h2 className="ds-heading text-[16px] text-[var(--fg)] m-0">本地入口</h2>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <label className="flex flex-col gap-1.5">
            <span className="text-xs font-medium text-[var(--fg)]">监听地址</span>
            <input
              className="ds-input text-sm px-3 py-2 w-full ds-mono"
              value={draft.host}
              onChange={(e) => set({ host: e.target.value })}
              spellCheck={false}
            />
            <span className="text-[11px] text-[var(--fg-3)]">修改后需重启进程生效</span>
          </label>
          <label className="flex flex-col gap-1.5">
            <span className="text-xs font-medium text-[var(--fg)]">端口</span>
            <input
              className="ds-input text-sm px-3 py-2 w-full ds-mono"
              value={draft.port}
              onChange={(e) => set({ port: e.target.value.replace(/[^0-9]/g, '') })}
              inputMode="numeric"
            />
            <span className="text-[11px] text-[var(--fg-3)]">修改后需重启进程生效</span>
          </label>
        </div>
        <label className="flex flex-col gap-1.5">
          <span className="text-xs font-medium text-[var(--fg)]">本地访问密钥</span>
          <div className="flex gap-2">
            <input
              className="ds-input text-sm px-3 py-2 flex-1 min-w-0 ds-mono"
              readOnly
              value={view.proxyKey || '（设置 PIN 后自动生成）'}
              spellCheck={false}
            />
            <Button variant="ghost" onClick={() => copy(view.proxyKey)} disabled={!view.proxyKey}>
              <Copy className="w-3.5 h-3.5" />
            </Button>
            <Button variant="subtle" onClick={regen} disabled={busy}>
              重新生成
            </Button>
          </div>
          <span className="text-[11px] text-[var(--fg-3)]">
            客户端需带此密钥（Bearer）才能访问 /v1。首次设置 PIN 时自动随机生成。
          </span>
        </label>
        <label className="flex flex-col gap-1.5">
          <span className="text-xs font-medium text-[var(--fg)]">出口代理（可选）</span>
          <input
            className="ds-input text-sm px-3 py-2 w-full ds-mono"
            placeholder="socks5h://127.0.0.1:7890"
            value={draft.egress}
            onChange={(e) => set({ egress: e.target.value })}
            spellCheck={false}
          />
        </label>
      </Card>

      <Card className="p-5">
        <h2 className="ds-heading text-[16px] text-[var(--fg)] m-0 mb-1">接到 Qoder</h2>
        <p className="text-xs text-[var(--fg-2)] m-0 mb-3">
          Qoder 自定义 provider（OpenAI 兼容），Base URL 填下面这个，模型填网关返回的 id。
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
