import React from 'react';
import {
  Server,
  Network,
  BarChart3,
  FileText,
  LayoutDashboard,
  Terminal,
  Sliders,
  ChevronLeft,
  ChevronRight,
  ShieldCheck,
  Activity,
} from 'lucide-react';

export type NavTab = 'services' | 'traces' | 'metrics' | 'logs' | 'dashboards' | 'sql' | 'builder';

interface SidebarProps {
  activeTab: NavTab;
  onTabChange: (tab: NavTab) => void;
  collapsed: boolean;
  onToggleCollapse: () => void;
  isConnected: boolean;
}

export const Sidebar: React.FC<SidebarProps> = ({
  activeTab,
  onTabChange,
  collapsed,
  onToggleCollapse,
  isConnected,
}) => {
  const mainNavItems = [
    {
      id: 'services' as NavTab,
      label: 'APM Services',
      description: 'RED metrics & health',
      icon: Server,
    },
    {
      id: 'traces' as NavTab,
      label: 'Traces',
      description: 'Distributed trace waterfalls',
      icon: Network,
    },
    {
      id: 'metrics' as NavTab,
      label: 'Metrics',
      description: 'Time series explorer',
      icon: BarChart3,
    },
    {
      id: 'logs' as NavTab,
      label: 'Logs',
      description: 'Structured event stream',
      icon: FileText,
    },
    {
      id: 'dashboards' as NavTab,
      label: 'Dashboards',
      description: 'APM executive panels',
      icon: LayoutDashboard,
    },
  ];

  const toolNavItems = [
    {
      id: 'sql' as NavTab,
      label: 'SQL Studio',
      description: 'Direct query console',
      icon: Terminal,
    },
    {
      id: 'builder' as NavTab,
      label: 'Chart Builder',
      description: 'Declarative telemetry charts',
      icon: Sliders,
    },
  ];

  return (
    <aside
      className={`bg-slate-950 border-r border-slate-800/80 flex flex-col shrink-0 transition-all duration-300 z-20 ${
        collapsed ? 'w-16' : 'w-64'
      }`}
    >
      {/* Brand Header */}
      <div className="h-14 border-b border-slate-800/80 px-3.5 flex items-center justify-between">
        {!collapsed ? (
          <div className="flex items-center gap-2.5">
            <div className="w-8 h-8 rounded-lg bg-gradient-to-br from-indigo-500 to-purple-600 flex items-center justify-center shadow-lg shadow-indigo-500/20 text-white font-bold text-sm tracking-wider">
              <Activity className="w-4 h-4" />
            </div>
            <div>
              <div className="font-bold text-sm tracking-tight text-white flex items-center gap-1.5">
                RTA APM
                <span className="text-[10px] font-mono px-1 py-0.5 rounded bg-indigo-500/20 text-indigo-300 border border-indigo-500/30">
                  LIVE
                </span>
              </div>
              <div className="text-[10px] text-slate-400 font-mono">Real-Time Observability Engine</div>
            </div>
          </div>
        ) : (
          <div className="w-8 h-8 mx-auto rounded-lg bg-gradient-to-br from-indigo-500 to-purple-600 flex items-center justify-center shadow-lg text-white font-bold">
            <Activity className="w-4 h-4" />
          </div>
        )}

        <button
          onClick={onToggleCollapse}
          className={`p-1.5 rounded-lg text-slate-400 hover:text-slate-200 hover:bg-slate-900 transition ${
            collapsed ? 'hidden' : 'block'
          }`}
          title={collapsed ? 'Expand Sidebar' : 'Collapse Sidebar'}
        >
          <ChevronLeft className="w-4 h-4" />
        </button>
      </div>

      {/* Nav Items List */}
      <div className="flex-1 overflow-y-auto px-2 py-4 space-y-6">
        {/* Main Section */}
        <div>
          {!collapsed && (
            <div className="px-2 mb-2 text-[10px] font-semibold tracking-wider text-slate-500 uppercase">
              Observability
            </div>
          )}
          <nav className="space-y-1">
            {mainNavItems.map((item) => {
              const Icon = item.icon;
              const isActive = activeTab === item.id;
              return (
                <button
                  key={item.id}
                  onClick={() => onTabChange(item.id)}
                  title={collapsed ? item.label : undefined}
                  className={`w-full flex items-center gap-3 px-3 py-2 rounded-lg text-xs font-medium transition-all group relative ${
                    isActive
                      ? 'bg-indigo-600/15 text-indigo-300 border border-indigo-500/30 shadow-sm'
                      : 'text-slate-400 hover:text-slate-200 hover:bg-slate-900/60'
                  }`}
                >
                  <Icon
                    className={`w-4 h-4 shrink-0 transition ${
                      isActive ? 'text-indigo-400' : 'text-slate-400 group-hover:text-slate-200'
                    }`}
                  />
                  {!collapsed && (
                    <div className="text-left flex-1 min-w-0">
                      <div className="truncate font-semibold">{item.label}</div>
                      <div className="text-[10px] text-slate-500 truncate">{item.description}</div>
                    </div>
                  )}
                  {isActive && (
                    <div className="absolute right-0 top-1/2 -translate-y-1/2 w-1 h-5 bg-indigo-500 rounded-l" />
                  )}
                </button>
              );
            })}
          </nav>
        </div>

        {/* Tools Section */}
        <div>
          {!collapsed && (
            <div className="px-2 mb-2 text-[10px] font-semibold tracking-wider text-slate-500 uppercase">
              Query & Analyze
            </div>
          )}
          <nav className="space-y-1">
            {toolNavItems.map((item) => {
              const Icon = item.icon;
              const isActive = activeTab === item.id;
              return (
                <button
                  key={item.id}
                  onClick={() => onTabChange(item.id)}
                  title={collapsed ? item.label : undefined}
                  className={`w-full flex items-center gap-3 px-3 py-2 rounded-lg text-xs font-medium transition-all group relative ${
                    isActive
                      ? 'bg-indigo-600/15 text-indigo-300 border border-indigo-500/30 shadow-sm'
                      : 'text-slate-400 hover:text-slate-200 hover:bg-slate-900/60'
                  }`}
                >
                  <Icon
                    className={`w-4 h-4 shrink-0 transition ${
                      isActive ? 'text-indigo-400' : 'text-slate-400 group-hover:text-slate-200'
                    }`}
                  />
                  {!collapsed && (
                    <div className="text-left flex-1 min-w-0">
                      <div className="truncate font-semibold">{item.label}</div>
                      <div className="text-[10px] text-slate-500 truncate">{item.description}</div>
                    </div>
                  )}
                  {isActive && (
                    <div className="absolute right-0 top-1/2 -translate-y-1/2 w-1 h-5 bg-indigo-500 rounded-l" />
                  )}
                </button>
              );
            })}
          </nav>
        </div>
      </div>

      {/* Storage Status Footer */}
      <div className="p-3 border-t border-slate-800/80 bg-slate-950/70">
        {!collapsed ? (
          <div className="p-2 rounded-lg bg-slate-900/60 border border-slate-800">
            <div className="flex items-center justify-between text-xs mb-1">
              <span className="text-[11px] font-medium text-slate-300 flex items-center gap-1.5">
                <span
                  className={`w-2 h-2 rounded-full ${
                    isConnected ? 'bg-emerald-400 animate-pulse' : 'bg-amber-400'
                  }`}
                />
                Telemetry Engine
              </span>
              <span className="text-[10px] text-emerald-400 font-mono">Connected</span>
            </div>
            <div className="text-[9px] text-slate-400 font-mono mt-0.5 flex items-center gap-1">
              <ShieldCheck className="w-2.5 h-2.5 text-emerald-400" /> Real-Time Analytics Pipeline
            </div>
          </div>
        ) : (
          <div className="w-full flex justify-center py-2" title="Telemetry Engine Connected">
            <span
              className={`w-2.5 h-2.5 rounded-full ${
                isConnected ? 'bg-emerald-400 animate-pulse' : 'bg-amber-400'
              }`}
            />
          </div>
        )}
      </div>
    </aside>
  );
};
