import React, { useState, useEffect, useRef } from 'react';
import { dbClient } from './db/mosaic';
import { TimeRangeFilter } from './db/queries';
import { fetchBackendServices, fetchBackendConfig, PresetItem } from './db/sources';
import { DEFAULT_BACKEND_URL, DEFAULT_BUCKET } from './config';
import { Sidebar, NavTab } from './components/common/Sidebar';
import { TopBar, RefreshInterval } from './components/common/TopBar';
import { ServicesOverview } from './components/services/ServicesOverview';
import { TracesExplorer } from './components/traces/TracesExplorer';
import { MetricsExplorer } from './components/metrics/MetricsExplorer';
import { LogsExplorer } from './components/logs/LogsExplorer';
import { DashboardOverview } from './components/dashboards/DashboardOverview';
import { CustomBuilder } from './components/builder/CustomBuilder';
import { SQLEditor } from './components/sql/SQLEditor';
import { AlertTriangle } from 'lucide-react';

export const App: React.FC = () => {
  const [activeTab, setActiveTab] = useState<NavTab>('services');
  const [services, setServices] = useState<string[]>([]);
  const [selectedService, setSelectedService] = useState<string>('ALL');
  const [sidebarCollapsed, setSidebarCollapsed] = useState<boolean>(false);
  const [presets, setPresets] = useState<PresetItem[]>([]);
  const [timeFilter, setTimeFilter] = useState<TimeRangeFilter>({
    preset: 'all',
    bucketInterval: "INTERVAL '5 minute'",
    durationSeconds: 30 * 24 * 3600,
  });
  const [refreshInterval, setRefreshInterval] = useState<RefreshInterval>('off');
  const [isRefreshing, setIsRefreshing] = useState<boolean>(false);
  const [refreshTrigger, setRefreshTrigger] = useState<number>(0);
  const [targetTraceId, setTargetTraceId] = useState<string | null>(null);

  const [isConnected, setIsConnected] = useState<boolean>(false);
  const [initError, setInitError] = useState<string | null>(null);

  const [endpoint] = useState<string>(DEFAULT_BACKEND_URL);
  const [bucket] = useState<string>(DEFAULT_BUCKET);
  const refreshTimerRef = useRef<any>(null);

  // Initialize query engine and load services
  const initEngine = async (ep = endpoint) => {
    setIsConnected(false);
    setInitError(null);
    try {
      await dbClient.init(ep, bucket, false);
      setIsConnected(true);

      // Load available services & config directly from backend APIs
      const [svcList, backendConfig] = await Promise.all([
        fetchBackendServices(ep),
        fetchBackendConfig(ep),
      ]);
      setServices(svcList);
      setPresets(backendConfig.presets);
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

  // Manual & Auto Refresh logic
  const triggerRefresh = () => {
    setIsRefreshing(true);
    setRefreshTrigger((prev) => prev + 1);
    setTimeout(() => setIsRefreshing(false), 600);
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
    setActiveTab('traces');
  };

  const navigateToMetrics = (service: string) => {
    setSelectedService(service);
    setActiveTab('metrics');
  };

  const navigateToLogs = (traceId?: string) => {
    if (traceId) {
      setTargetTraceId(traceId);
    }
    setActiveTab('logs');
  };

  const navigateToTrace = (traceId: string) => {
    setActiveTab('traces');
  };

  return (
    <div className="min-h-screen flex bg-[#090d16] text-slate-100 font-sans antialiased overflow-hidden">
      {/* Collapsible Observability Sidebar */}
      <Sidebar
        activeTab={activeTab}
        onTabChange={setActiveTab}
        collapsed={sidebarCollapsed}
        onToggleCollapse={() => setSidebarCollapsed(!sidebarCollapsed)}
        isConnected={isConnected}
      />

      {/* Main Content Area */}
      <div className="flex-1 flex flex-col min-w-0 h-screen overflow-hidden">
        {/* Global Control Bar */}
        <TopBar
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

        {/* Viewport Canvas */}
        <main className="flex-1 overflow-y-auto p-4 md:p-6 bg-slate-950/40">
          <div className="max-w-[1600px] w-full mx-auto">
            {initError && (
              <div className="mb-4 bg-amber-500/10 border border-amber-500/20 text-amber-300 p-4 rounded-xl flex items-start gap-3 text-xs font-mono">
                <AlertTriangle className="w-4 h-4 text-amber-400 shrink-0 mt-0.5" />
                <div>
                  <div className="font-semibold text-amber-200">Telemetry Engine Notice:</div>
                  <div>{initError}</div>
                  <div className="text-slate-400 mt-1 font-sans">
                    Ensure backend and telemetry pipeline services are running.
                  </div>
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
                initialTraceId={targetTraceId}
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

        {/* Status Strip Footer */}
        <footer className="h-7 border-t border-slate-800/80 bg-slate-950 px-4 flex items-center justify-between text-[11px] text-slate-500 font-mono select-none">
          <div className="flex items-center gap-2">
            <span className="flex items-center gap-1.5 text-emerald-400">
              <span className="w-1.5 h-1.5 rounded-full bg-emerald-400 animate-pulse" />
              Telemetry Pipeline Active
            </span>
          </div>
          <div className="hidden sm:flex items-center gap-3">
            <span>OTel Traces, Metrics & Logs Pipeline</span>
            <span>•</span>
            <span className="text-slate-400">RTA Observability Suite</span>
          </div>
        </footer>
      </div>
    </div>
  );
};

export default App;
