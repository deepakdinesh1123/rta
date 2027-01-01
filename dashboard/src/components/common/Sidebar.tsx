import React from 'react';
import {
  Server,
  Network,
  BarChart3,
  FileText,
  LayoutDashboard,
  Terminal,
  Sliders,
  PanelLeftClose,
  PanelLeftOpen,
  Activity,
} from 'lucide-react';
import { cn } from '@/lib/utils';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';

export type NavTab = 'services' | 'traces' | 'metrics' | 'logs' | 'dashboards' | 'sql' | 'builder';

interface SidebarProps {
  activeTab: NavTab;
  onTabChange: (tab: NavTab) => void;
  collapsed: boolean;
  onToggleCollapse: () => void;
  isConnected: boolean;
}

const OBSERVABILITY_NAV: { id: NavTab; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
  { id: 'services', label: 'Services', icon: Server },
  { id: 'traces', label: 'Traces', icon: Network },
  { id: 'metrics', label: 'Metrics', icon: BarChart3 },
  { id: 'logs', label: 'Logs', icon: FileText },
  { id: 'dashboards', label: 'Dashboards', icon: LayoutDashboard },
];

const EXPLORE_NAV: { id: NavTab; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
  { id: 'sql', label: 'SQL Studio', icon: Terminal },
  { id: 'builder', label: 'Chart Builder', icon: Sliders },
];

export const Sidebar: React.FC<SidebarProps> = ({
  activeTab,
  onTabChange,
  collapsed,
  onToggleCollapse,
  isConnected,
}) => {
  const renderNavItem = (item: (typeof OBSERVABILITY_NAV)[number]) => {
    const Icon = item.icon;
    const isActive = activeTab === item.id;

    const btn = (
      <button
        key={item.id}
        onClick={() => onTabChange(item.id)}
        className={cn(
          'relative flex w-full items-center gap-2.5 rounded-sm px-2.5 py-1.5 text-xs font-medium transition-colors cursor-pointer',
          collapsed && 'justify-center px-0',
          isActive
            ? 'bg-accent text-foreground'
            : 'text-muted-foreground hover:bg-accent/60 hover:text-foreground'
        )}
      >
        {isActive && (
          <span className="absolute left-0 top-1 bottom-1 w-0.5 rounded-r bg-primary" />
        )}
        <Icon className={cn('h-4 w-4 shrink-0', isActive ? 'text-primary' : 'text-muted-foreground')} />
        {!collapsed && <span className="truncate">{item.label}</span>}
      </button>
    );

    if (collapsed) {
      return (
        <Tooltip key={item.id}>
          <TooltipTrigger asChild>{btn}</TooltipTrigger>
          <TooltipContent side="right">{item.label}</TooltipContent>
        </Tooltip>
      );
    }

    return btn;
  };

  return (
    <aside
      className={cn(
        'flex shrink-0 flex-col border-r border-sidebar-border bg-sidebar transition-[width] duration-200 z-20',
        collapsed ? 'w-[52px]' : 'w-[212px]'
      )}
    >
      {/* Brand Header */}
      <div className="flex h-12 items-center justify-between border-b border-sidebar-border px-3">
        <div className={cn('flex items-center gap-2 min-w-0', collapsed && 'mx-auto')}>
          <div className="flex h-6 w-6 shrink-0 items-center justify-center rounded-sm bg-primary/15 border border-primary/30 text-primary">
            <Activity className="h-3.5 w-3.5" />
          </div>
          {!collapsed && (
            <span className="text-xs font-semibold tracking-tight text-foreground truncate">
              Sutra
            </span>
          )}
        </div>
        {!collapsed && (
          <button
            onClick={onToggleCollapse}
            className="rounded-sm p-1 text-muted-foreground hover:bg-accent hover:text-foreground transition-colors cursor-pointer"
            title="Collapse sidebar"
          >
            <PanelLeftClose className="h-3.5 w-3.5" />
          </button>
        )}
      </div>

      {/* Navigation Sections */}
      <div className="flex-1 overflow-y-auto px-2 py-3 space-y-5">
        <div>
          {!collapsed && (
            <div className="px-2.5 mb-1.5 text-[10px] font-medium uppercase tracking-wider text-muted-foreground/70">
              Observability
            </div>
          )}
          <nav className="space-y-0.5">{OBSERVABILITY_NAV.map(renderNavItem)}</nav>
        </div>

        <div>
          {!collapsed && (
            <div className="px-2.5 mb-1.5 text-[10px] font-medium uppercase tracking-wider text-muted-foreground/70">
              Explore
            </div>
          )}
          <nav className="space-y-0.5">{EXPLORE_NAV.map(renderNavItem)}</nav>
        </div>
      </div>

      {/* Bottom Status & Expand Control */}
      <div className="border-t border-sidebar-border p-2 space-y-1.5">
        {collapsed && (
          <Tooltip>
            <TooltipTrigger asChild>
              <button
                onClick={onToggleCollapse}
                className="flex w-full items-center justify-center rounded-sm py-1.5 text-muted-foreground hover:bg-accent hover:text-foreground transition-colors cursor-pointer"
                title="Expand sidebar"
              >
                <PanelLeftOpen className="h-3.5 w-3.5" />
              </button>
            </TooltipTrigger>
            <TooltipContent side="right">Expand sidebar</TooltipContent>
          </Tooltip>
        )}

        <div
          className={cn(
            'flex items-center gap-2 rounded-sm px-2 py-1 text-[11px] text-muted-foreground',
            collapsed && 'justify-center px-0'
          )}
          title={isConnected ? 'Backend connected' : 'Backend disconnected'}
        >
          <span
            className={cn(
              'h-2 w-2 shrink-0 rounded-full',
              isConnected ? 'bg-emerald-500' : 'bg-amber-500'
            )}
          />
          {!collapsed && (
            <span className="truncate font-mono text-[10px]">
              {isConnected ? 'Engine Ready' : 'Connecting...'}
            </span>
          )}
        </div>
      </div>
    </aside>
  );
};
