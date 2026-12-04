import { useState } from 'react';
import { AppShell } from '@/components/layout/AppShell';
import { ToastProvider } from '@/hooks/useToast';
import { ToastViewport } from '@/components/ui/ToastViewport';
import { useTheme } from '@/hooks/useTheme';
import { OverviewPage } from '@/pages/OverviewPage';
import { SettingsPage } from '@/pages/SettingsPage';
import { LogsPage } from '@/pages/LogsPage';
import { ModelsPage } from '@/pages/ModelsPage';
import { QoderPage } from '@/pages/QoderPage';
import { DshPage } from '@/pages/DshPage';
import type { TabId } from '@/lib/format';

function Shell() {
  const [tab, setTab] = useState<TabId>('overview');
  const { theme, isDark, setTheme, toggleDarkMode } = useTheme();

  return (
    <AppShell activeTab={tab} onSelectTab={setTab} theme={theme} isDark={isDark} onToggleDark={toggleDarkMode} onSetTheme={setTheme}>
      {tab === 'overview' && <OverviewPage onGoto={(t) => setTab(t)} />}
      {tab === 'settings' && <SettingsPage />}
      {tab === 'logs' && <LogsPage />}
      {tab === 'models' && <ModelsPage />}
      {tab === 'qoder' && <QoderPage />}
      {tab === 'dsh' && <DshPage />}
    </AppShell>
  );
}

export default function App() {
  return (
    <ToastProvider>
      <Shell />
      <ToastViewport />
    </ToastProvider>
  );
}
