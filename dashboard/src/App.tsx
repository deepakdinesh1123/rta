import React, { useState, useEffect, useRef } from 'react';
import { TimeRangeFilter } from '@/db/queryClient';
import { fetchBackendServices, fetchBackendConfig, PresetItem, MetricsDisplayConfig } from '@/db/sources';
import { DEFAULT_BACKEND_URL } from '@/config';
import { Sidebar, NavTab } from '@/components/common/Sidebar';
import { TopBar, RefreshInterval } from '@/components/common/TopBar';
import { ServicesOverview } from '@/components/services/ServicesOverview';
import { TracesExplorer } from '@/components/traces/TracesExplorer';
import { MetricsExplorer } from '@/components/metrics/MetricsExplorer';
import { LogsExplorer } from '@/components/logs/LogsExplorer';
import { DashboardOverview } from '@/components/dashboards/DashboardOverview';
import { CustomBuilder } from '@/components/builder/CustomBuilder';
import { SQLEditor } from '@/components/sql/SQLEditor';
import { TooltipProvider } from '@/components/ui/tooltip';
import { AlertTriangle } from 'lucide-react';

export const App: React.FC = () => {
  const [activeTab, setActiveTab] = useState<NavTab>('services');
  const [services, setServices] = useState<string[]>([]);
  const [selectedService, setSelectedService] = useState<string>('ALL');
  const [sidebarCollapsed, setSidebarCollapsed] = useState<boolean>(false);
  const [environment, setEnvironment] = useState<string | undefined>(undefined);
  const [presets, setPresets] = useState<PresetItem[]>([]);
  const [metricsConfig, setMetricsConfig] = useState<MetricsDisplayConfig | undefined>(undefined);
  const [timeFilter, setTimeFilter] = useState<TimeRangeFilter>({
    preset: '1h',
    bucketInterval: "INTERVAL '1 minute'",
    durationSeconds: 3600,
  });
  const [refreshInterval, setRefreshInterval] = useState<RefreshInterval>('off');
  const [isRefreshing, setIsRefreshing] = useState<boolean>(false);
  const [refreshTrigger, setRefreshTrigger] = useState<number>(0);
  const [targetLogTraceId, setTargetLogTraceId] = useState<string | null>(null);
  const [targetTraceId, setTargetTraceId] = useState<string | null>(null);

  const [isConnected, setIsConnected] = useState<boolean>(false);
  const [initError, setInitError] = useState<string | null>(null);

  const [endpoint] = useState<string>(DEFAULT_BACKEND_URL);
  const refreshTimerRef = useRef<ReturnType<typeof setInterval> | null>(null);

  const initEngine = async (ep = endpoint) => {
    setIsConnected(false);
    setInitError(null);
    try {
      const [svcList, backendConfig] = await Promise.all([
        fetchBackendServices(ep),
        fetchBackendConfig(ep),
      ]);
      setIsConnected(true);
      setServices(svcList);
      setEnvironment(backendConfig.environment);
      setPresets(backendConfig.presets);
      setMetricsConfig(backendConfig.metrics_config);
      if (backendConfig.default_preset) {
        const def = backendConfig.presets.find((p) => p.id === backendConfig.default_preset);
        if (def) {
          setTimeFilter({
            preset: def.id,
            bucketInterval: def.bucket_interval,
            durationSeconds: def.duration_seconds,
          });
        }
      }
    } catch (err: any) {
      console.error('Failed to initialize telemetry engine:', err);
      setInitError(err?.message || String(err));
    }
  };

  useEffect(() => {
    initEngine();
  }, []);

  const triggerRefresh = () => {
    setIsRefreshing(true);
    setRefreshTrigger((prev) => prev + 1);
    setTimeout(() => setIsRefreshing(false), 500);
  };

  useEffect(() => {
    if (refreshTimerRef.current) {
      clearInterval(refreshTimerRef.current);
      refreshTimerRef.current = null;
    }

    if (refreshInterval === '10s') {
      refreshTimerRef.current = setInterval(triggerRefresh, 10000);
    } else if (refreshInterval === '30s') {
      refreshTimerRef.current = setInterval(triggerRefresh, 30000);
    } else if (refreshInterval === '1m') {
      refreshTimerRef.current = setInterval(triggerRefresh, 60000);
    }

    return () => {
      if (refreshTimerRef.current) clearInterval(refreshTimerRef.current);
    };
  }, [refreshInterval]);

  const navigateToTraces = (service: string) => {
    setSelectedService(service);
    setTargetTraceId(null);
    setActiveTab('traces');
  };

  const navigateToMetrics = (service: string) => {
    setSelectedService(service);
    setActiveTab('metrics');
  };

  const navigateToLogs = (traceId?: string) => {
    if (traceId) {
      setTargetLogTraceId(traceId);
    }
    setActiveTab('logs');
  };

  const navigateToTrace = (traceId: string) => {
    setTargetTraceId(traceId);
    setActiveTab('traces');
  };

  return (
    <TooltipProvider delayDuration={150}>
      <div className="min-h-screen flex bg-background text-foreground font-sans antialiased overflow-hidden">
        <Sidebar
          activeTab={activeTab}
          onTabChange={setActiveTab}
          collapsed={sidebarCollapsed}
          onToggleCollapse={() => setSidebarCollapsed(!sidebarCollapsed)}
          isConnected={isConnected}
        />

        <div className="flex-1 flex flex-col min-w-0 h-screen overflow-hidden">
          <TopBar
            environment={environment}
            services={services}
            selectedService={selectedService}
            onServiceChange={setSelectedService}
            timeFilter={timeFilter}
            onTimeFilterChange={setTimeFilter}
            presets={presets}
            refreshInterval={refreshInterval}
            onRefreshIntervalChange={setRefreshInterval}
            onRefresh={triggerRefresh}
            isRefreshing={isRefreshing}
          />

          <main className="flex-1 overflow-y-auto p-4 md:p-5">
            <div className="max-w-[1640px] w-full mx-auto">
              {initError && (
                <div className="mb-4 rounded-md border border-amber-500/30 bg-amber-500/10 px-3.5 py-2.5 flex items-start gap-2.5 text-xs">
                  <AlertTriangle className="w-4 h-4 text-amber-400 shrink-0 mt-0.5" />
                  <div className="min-w-0">
                    <span className="font-semibold text-amber-300">Backend unreachable: </span>
                    <span className="font-mono text-amber-200/90">{initError}</span>
                  </div>
                </div>
              )}

              {activeTab === 'services' && (
                <ServicesOverview
                  endpoint={endpoint}
                  timeFilter={timeFilter}
                  onNavigateToTraces={navigateToTraces}
                  onNavigateToMetrics={navigateToMetrics}
                  refreshTrigger={refreshTrigger}
                />
              )}

              {activeTab === 'dashboards' && (
                <DashboardOverview
                  endpoint={endpoint}
                  selectedService={selectedService}
                  timeFilter={timeFilter}
                  refreshTrigger={refreshTrigger}
                />
              )}

              {activeTab === 'traces' && (
                <TracesExplorer
                  endpoint={endpoint}
                  selectedService={selectedService}
                  timeFilter={timeFilter}
                  refreshTrigger={refreshTrigger}
                  initialTraceId={targetTraceId}
                  onNavigateToLogs={navigateToLogs}
                />
              )}

              {activeTab === 'metrics' && (
                <MetricsExplorer
                  endpoint={endpoint}
                  services={services}
                  selectedService={selectedService}
                  onServiceChange={setSelectedService}
                  timeFilter={timeFilter}
                  refreshTrigger={refreshTrigger}
                  metricsConfig={metricsConfig}
                />
              )}

              {activeTab === 'logs' && (
                <LogsExplorer
                  endpoint={endpoint}
                  services={services}
                  selectedService={selectedService}
                  onServiceChange={setSelectedService}
                  timeFilter={timeFilter}
                  refreshTrigger={refreshTrigger}
                  initialTraceId={targetLogTraceId}
                  onNavigateToTrace={navigateToTrace}
                />
              )}

              {activeTab === 'sql' && (
                <SQLEditor endpoint={endpoint} timeFilter={timeFilter} />
              )}

              {activeTab === 'builder' && (
                <CustomBuilder endpoint={endpoint} />
              )}
            </div>
          </main>

          <footer className="h-6 shrink-0 border-t border-border bg-sidebar px-4 flex items-center justify-between text-[11px] text-muted-foreground font-mono select-none">
            <div className="flex items-center gap-2">
              <span
                className={`h-1.5 w-1.5 rounded-full ${
                  isConnected ? 'bg-emerald-500' : 'bg-amber-500'
                }`}
              />
              <span>{isConnected ? 'Connected' : 'Disconnected'}</span>
            </div>
            <div className="hidden sm:flex items-center gap-2 text-[10px]">
              <span>Sutra</span>
              <span>·</span>
              <span>DuckLake Server Query Engine</span>
            </div>
          </footer>
        </div>
      </div>
    </TooltipProvider>
  );
};

export default App;
