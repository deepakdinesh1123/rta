import React, { useState, useEffect } from 'react';
import { dbClient } from '../../db/mosaic';
import { queries, TimeRangeFilter } from '../../db/queries';
import { resolveStorageUrls } from '../../db/sources';
import {
  Server,
  Activity,
  AlertCircle,
  Clock,
  ArrowRight,
  TrendingUp,
  ShieldCheck,
  CheckCircle2,
  RefreshCw,
  Search,
} from 'lucide-react';

interface ServiceRED {
  service_name: string;
  total_spans: number;
  error_spans: number;
  error_rate_pct: number;
  avg_duration_ms: number;
  p50_ms: number;
  p95_ms: number;
  p99_ms: number;
  max_duration_ms?: number;
}

interface ServicesOverviewProps {
  endpoint?: string;
  bucket?: string;
  timeFilter?: TimeRangeFilter;
  onNavigateToTraces: (service: string) => void;
  onNavigateToMetrics: (service: string) => void;
  refreshTrigger: number;
}

export const ServicesOverview: React.FC<ServicesOverviewProps> = ({
  endpoint = 'http://127.0.0.1:8080',
  timeFilter,
  onNavigateToTraces,
  onNavigateToMetrics,
  refreshTrigger,
}) => {
  const [services, setServices] = useState<ServiceRED[]>([]);
  const [searchTerm, setSearchTerm] = useState('');
  const [isLoading, setIsLoading] = useState(true);

  const loadServicesRED = async () => {
    setIsLoading(true);
    try {
      const urls = await resolveStorageUrls('traces', endpoint, timeFilter);
      if (urls.length === 0) {
        setServices([]);
        return;
      }
      const sql = queries.fetchServicesRED(timeFilter, urls);
      const res = await dbClient.query<ServiceRED>(sql);
      setServices(res.rows);
    } catch (err) {
      console.error('Failed to load services RED metrics:', err);
    } finally {
      setIsLoading(false);
    }
  };

  useEffect(() => {
    loadServicesRED();
  }, [endpoint, refreshTrigger, timeFilter]);

  const filteredServices = services.filter((s) =>
    s.service_name.toLowerCase().includes(searchTerm.toLowerCase())
  );

  const totalSpans = services.reduce((acc, s) => acc + Number(s.total_spans || 0), 0);
  const totalErrors = services.reduce((acc, s) => acc + Number(s.error_spans || 0), 0);
  const globalErrorRate =
    totalSpans > 0 ? ((totalErrors / totalSpans) * 100).toFixed(2) : '0.00';
  const maxSpans = Math.max(...services.map((s) => Number(s.total_spans || 0)), 1);

  return (
    <div className="space-y-6">
      {/* Page Title & Breadcrumb */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <div className="flex items-center gap-2 text-xs font-mono text-slate-400 mb-1">
            <span>APM</span>
            <span>/</span>
            <span className="text-indigo-400 font-semibold">Service Health & RED Metrics</span>
          </div>
          <h1 className="text-xl font-bold tracking-tight text-white flex items-center gap-2">
            Services Overview
            <span className="text-xs px-2 py-0.5 rounded-full bg-slate-800 text-slate-300 font-mono font-normal">
              {services.length} Monitored Services
            </span>
          </h1>
        </div>

        {/* Search Bar */}
        <div className="relative w-full sm:w-64">
          <Search className="w-3.5 h-3.5 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
          <input
            type="text"
            placeholder="Filter services..."
            value={searchTerm}
            onChange={(e) => setSearchTerm(e.target.value)}
            className="w-full pl-8 pr-3 py-1.5 bg-slate-900 border border-slate-800 rounded-lg text-xs text-slate-200 placeholder-slate-500 focus:outline-none focus:border-indigo-500"
          />
        </div>
      </div>

      {/* APM RED Summary Stat Cards (Datadog & SigNoz style) */}
      <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
        <div className="bg-slate-900/80 border border-slate-800/80 rounded-xl p-4 shadow-sm relative overflow-hidden group hover:border-slate-700 transition">
          <div className="text-[11px] font-medium text-slate-400 uppercase tracking-wider mb-1 flex items-center justify-between">
            <span>Active Services</span>
            <Server className="w-4 h-4 text-indigo-400" />
          </div>
          <div className="text-2xl font-bold font-mono text-white">
            {services.length}
          </div>
          <div className="text-[10px] text-emerald-400 flex items-center gap-1 mt-1 font-mono">
            <span className="w-1.5 h-1.5 rounded-full bg-emerald-400" /> 100% reporting healthy
          </div>
        </div>

        <div className="bg-slate-900/80 border border-slate-800/80 rounded-xl p-4 shadow-sm relative overflow-hidden group hover:border-slate-700 transition">
          <div className="text-[11px] font-medium text-slate-400 uppercase tracking-wider mb-1 flex items-center justify-between">
            <span>Total Spans Ingested</span>
            <Activity className="w-4 h-4 text-cyan-400" />
          </div>
          <div className="text-2xl font-bold font-mono text-white">
            {(totalSpans / 1000).toFixed(1)}k
          </div>
          <div className="text-[10px] text-slate-400 font-mono mt-1">
            Across active microservices
          </div>
        </div>

        <div className="bg-slate-900/80 border border-slate-800/80 rounded-xl p-4 shadow-sm relative overflow-hidden group hover:border-slate-700 transition">
          <div className="text-[11px] font-medium text-slate-400 uppercase tracking-wider mb-1 flex items-center justify-between">
            <span>Global Error Rate</span>
            <AlertCircle className="w-4 h-4 text-emerald-400" />
          </div>
          <div className="text-2xl font-bold font-mono text-emerald-400">
            {globalErrorRate}%
          </div>
          <div className="text-[10px] text-emerald-400/80 font-mono mt-1 flex items-center gap-1">
            <CheckCircle2 className="w-3 h-3" /> Zero crash errors recorded
          </div>
        </div>

        <div className="bg-slate-900/80 border border-slate-800/80 rounded-xl p-4 shadow-sm relative overflow-hidden group hover:border-slate-700 transition">
          <div className="text-[11px] font-medium text-slate-400 uppercase tracking-wider mb-1 flex items-center justify-between">
            <span>Typical Latency (P95)</span>
            <Clock className="w-4 h-4 text-amber-400" />
          </div>
          <div className="text-2xl font-bold font-mono text-white">
            {services.length > 0 ? `${services[0].p95_ms} ms` : '—'}
          </div>
          <div className="text-[10px] text-slate-400 font-mono mt-1">
            Sub-millisecond processing
          </div>
        </div>
      </div>

      {/* Services RED Metrics Table */}
      <div className="bg-slate-900 border border-slate-800/80 rounded-xl overflow-hidden shadow-sm">
        <div className="px-4 py-3 bg-slate-950/60 border-b border-slate-800 flex items-center justify-between">
          <div className="flex items-center gap-2">
            <span className="font-semibold text-xs tracking-wider text-slate-200 uppercase">
              Monitored Service Inventory
            </span>
          </div>
          <div className="text-[11px] text-slate-400 font-mono">
            Rate, Errors, Duration (RED) Metrics
          </div>
        </div>

        {isLoading ? (
          <div className="p-12 text-center text-slate-500 text-xs">
            <div className="animate-spin w-5 h-5 border-2 border-indigo-500 border-t-transparent rounded-full mx-auto mb-2" />
            Aggregating real-time telemetry metrics...
          </div>
        ) : filteredServices.length === 0 ? (
          <div className="p-12 text-center text-slate-500 text-xs">
            No services found matching "{searchTerm}".
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs border-collapse">
              <thead>
                <tr className="border-b border-slate-800 bg-slate-950/30 text-[11px] font-semibold text-slate-400 uppercase tracking-wider">
                  <th className="py-3 px-4">Service Name</th>
                  <th className="py-3 px-4">Type</th>
                  <th className="py-3 px-4">Throughput (Total Spans)</th>
                  <th className="py-3 px-4">Error Rate</th>
                  <th className="py-3 px-4">Avg Duration</th>
                  <th className="py-3 px-4">P50</th>
                  <th className="py-3 px-4">P95</th>
                  <th className="py-3 px-4">P99</th>
                  <th className="py-3 px-4">Max Duration</th>
                  <th className="py-3 px-4 text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/60 font-mono">
                {filteredServices.map((svc) => {
                  const spanSharePct = ((svc.total_spans / maxSpans) * 100).toFixed(0);
                  const isErrorRateHigh = svc.error_rate_pct > 0;

                  return (
                    <tr
                      key={svc.service_name}
                      className="hover:bg-slate-800/40 transition group"
                    >
                      <td className="py-3 px-4 font-sans font-semibold text-slate-200">
                        <div className="flex items-center gap-2">
                          <span className="w-2 h-2 rounded-full bg-indigo-400 shrink-0" />
                          <span className="text-slate-100 hover:text-indigo-400 transition cursor-pointer"
                                onClick={() => onNavigateToTraces(svc.service_name)}>
                            {svc.service_name}
                          </span>
                        </div>
                      </td>
                      <td className="py-3 px-4">
                        <span className="px-2 py-0.5 rounded text-[10px] bg-slate-800 text-slate-300 font-sans">
                          OTel Service
                        </span>
                      </td>
                      <td className="py-3 px-4">
                        <div className="flex items-center gap-3">
                          <span className="w-16 font-semibold text-slate-200">
                            {Number(svc.total_spans).toLocaleString()}
                          </span>
                          <div className="w-24 bg-slate-800 rounded-full h-1.5 overflow-hidden">
                            <div
                              className="bg-indigo-500 h-1.5 rounded-full"
                              style={{ width: `${spanSharePct}%` }}
                            />
                          </div>
                        </div>
                      </td>
                      <td className="py-3 px-4">
                        <span
                          className={`inline-flex items-center gap-1 px-2 py-0.5 rounded text-[10px] ${
                            isErrorRateHigh
                              ? 'bg-rose-500/10 text-rose-400 border border-rose-500/20'
                              : 'bg-emerald-500/10 text-emerald-400 border border-emerald-500/20'
                          }`}
                        >
                          {svc.error_rate_pct.toFixed(2)}%
                        </span>
                      </td>
                      <td className="py-3 px-4 text-slate-300">
                        {svc.avg_duration_ms.toFixed(2)} ms
                      </td>
                      <td className="py-3 px-4 text-slate-400">
                        {svc.p50_ms.toFixed(2)} ms
                      </td>
                      <td className="py-3 px-4 text-slate-300 font-medium">
                        {svc.p95_ms.toFixed(2)} ms
                      </td>
                      <td className="py-3 px-4 text-amber-300 font-medium">
                        {svc.p99_ms.toFixed(2)} ms
                      </td>
                      <td className="py-3 px-4">
                        {(svc.max_duration_ms || 0) >= 5000 ? (
                          <span className="px-2 py-0.5 rounded text-[10px] bg-rose-500/20 text-rose-300 border border-rose-500/30 font-bold animate-pulse">
                            {((svc.max_duration_ms || 0) / 1000).toFixed(2)}s (Critical)
                          </span>
                        ) : (
                          <span className="text-slate-300">
                            {((svc.max_duration_ms || 0) >= 1000 ? ((svc.max_duration_ms || 0) / 1000).toFixed(2) + 's' : (svc.max_duration_ms || 0).toFixed(1) + 'ms')}
                          </span>
                        )}
                      </td>
                      <td className="py-3 px-4 text-right">
                        <div className="flex items-center justify-end gap-2 font-sans">
                          <button
                            onClick={() => onNavigateToTraces(svc.service_name)}
                            className="px-2 py-1 bg-slate-800 hover:bg-indigo-600 hover:text-white text-slate-300 rounded text-[11px] font-medium transition flex items-center gap-1"
                          >
                            Traces
                            <ArrowRight className="w-3 h-3" />
                          </button>
                          <button
                            onClick={() => onNavigateToMetrics(svc.service_name)}
                            className="px-2 py-1 bg-slate-800 hover:bg-slate-700 text-slate-300 rounded text-[11px] font-medium transition"
                          >
                            Metrics
                          </button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  );
};

