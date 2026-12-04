import React from 'react';
import { LayoutDashboard, ListTree, Moon, Settings, Sun, Boxes, Plug, SquareTerminal } from 'lucide-react';
import type { ThemeId } from '@/hooks/useTheme';
import type { TabId } from '@/lib/format';

interface NavItem {
  id: TabId;
  label: string;
  icon: React.ComponentType<{ className?: string }>;
}

const NAV: NavItem[] = [
  { id: 'overview', label: '概览', icon: LayoutDashboard },
  { id: 'settings', label: '配置', icon: Settings },
  { id: 'models', label: '模型', icon: Boxes },
  { id: 'qoder', label: 'Qoder 接入', icon: Plug },
  { id: 'dsh', label: 'dsh 接入', icon: SquareTerminal },
  { id: 'logs', label: '请求日志', icon: ListTree },
];

interface AppShellProps {
  activeTab: TabId;
  onSelectTab: (tab: TabId) => void;
  theme: ThemeId;
  isDark: boolean;
  onToggleDark: () => void;
  onSetTheme: (t: ThemeId) => void;
  children: React.ReactNode;
}

export function AppShell({ activeTab, onSelectTab, isDark, onToggleDark, children }: AppShellProps) {
  return (
    <div className="min-h-dvh bg-[var(--canvas)] text-[var(--fg)] flex">
      <aside className="hidden md:flex flex-col w-[196px] shrink-0 bg-[var(--sidebar)] border-r border-[var(--border)]">
        <div className="px-4 py-4 border-b border-[var(--border)]">
          <div className="ds-heading text-[15px] leading-tight">qoder shim</div>
          <div className="ds-mono text-[10px] text-[var(--fg-3)] mt-0.5">opencode-go</div>
        </div>
        <nav className="flex-1 p-2 flex flex-col gap-0.5">
          {NAV.map((item) => {
            const Icon = item.icon;
            const active = item.id === activeTab;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => onSelectTab(item.id)}
                className={[
                  'flex items-center gap-2 px-2.5 py-2 rounded-[var(--radius-sm)] text-[13px] text-left transition-colors cursor-pointer',
                  active
                    ? 'bg-[var(--surface)] text-[var(--fg)] font-medium shadow-[var(--shadow)]'
                    : 'text-[var(--fg-2)] hover:bg-[var(--surface-hover)] hover:text-[var(--fg)]',
                ].join(' ')}
              >
                <Icon className="w-4 h-4" />
                {item.label}
              </button>
            );
          })}
        </nav>
        <div className="p-2 border-t border-[var(--border)]">
          <button
            type="button"
            onClick={onToggleDark}
            className="flex items-center gap-2 px-2.5 py-2 rounded-[var(--radius-sm)] text-xs text-[var(--fg-2)] hover:bg-[var(--surface-hover)] w-full cursor-pointer"
          >
            {isDark ? <Sun className="w-4 h-4" /> : <Moon className="w-4 h-4" />}
            {isDark ? '浅色' : '深色'}
          </button>
        </div>
      </aside>

      <div className="flex-1 flex flex-col min-w-0">
        <header className="md:hidden flex items-center gap-1 px-3 py-2 border-b border-[var(--border)] bg-[var(--sidebar)] overflow-x-auto">
          {NAV.map((item) => (
            <button
              key={item.id}
              type="button"
              onClick={() => onSelectTab(item.id)}
              className={[
                'px-2.5 py-1.5 rounded-[var(--radius-sm)] text-xs whitespace-nowrap cursor-pointer',
                item.id === activeTab
                  ? 'bg-[var(--surface)] text-[var(--fg)] font-medium'
                  : 'text-[var(--fg-2)]',
              ].join(' ')}
            >
              {item.label}
            </button>
          ))}
          <button type="button" onClick={onToggleDark} className="ml-auto p-1.5 text-[var(--fg-2)] cursor-pointer">
            {isDark ? <Sun className="w-4 h-4" /> : <Moon className="w-4 h-4" />}
          </button>
        </header>
        <main className="flex-1 overflow-y-auto p-4 md:p-6 ds-page-enter">{children}</main>
      </div>
    </div>
  );
}
