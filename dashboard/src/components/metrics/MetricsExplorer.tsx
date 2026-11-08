import React, { useState, useEffect } from 'react';
import { dbClient } from '../../db/mosaic';
import { queries, TimeRangeFilter } from '../../db/queries';
import { resolveStorageUrls } from '../../db/sources';
import { MetricTimeSeries } from './MetricTimeSeries';
import {
  Activity,
  BarChart2,
  TrendingUp,
  Hash,
  RefreshCw,
  Search,
  Server,
} from 'lucide-react';

interface MetricsExplorerProps {
  endpoint?: string;
  services: string[];
  selectedService: string;
  onServiceChange: (service: string) => void;
  bucket?: string;
  timeFilter?: TimeRangeFilter;
  refreshTrigger: number;
}

interface MetricMeta {
  metric_name: string;
  metric_type: string;
  metric_unit: string;
}

export const MetricsExplorer: React.FC<MetricsExplorerProps> = ({
  endpoint,
  services,
  selectedService,
  onServiceChange,
  timeFilter,
  refreshTrigger,
}) => {
  const [metricList, setMetricList] = useState<MetricMeta[]>([]);
  const [selectedMetric, setSelectedMetric] = useState<string>('');
  const [seriesData, setSeriesData] = useState<any[]>([]);
  const [searchTerm, setSearchTerm] = useState('');
  const [isLoading, setIsLoading] = useState(false);

  // Load available metrics
  const loadMetricList = async () => {
    try {
      const urls = await resolveStorageUrls('metrics', endpoint || '', timeFilter, selectedService);
      if (urls.length === 0) {
        setMetricList([]);
        setSelectedMetric('');
        setSeriesData([]);
        return;
      }
      const sql = queries.fetchMetricNames(selectedService, timeFilter, urls);
      const res = await dbClient.query<MetricMeta>(sql);
      setMetricList(res.rows);
      if (
        res.rows.length > 0 &&
        (!selectedMetric || !res.rows.some((m) => m.metric_name === selectedMetric))
      ) {
        setSelectedMetric(res.rows[0].metric_name);
      }
    } catch (err) {
      console.error('Failed to load metric list:', err);
    }
  };

  // Load series data for selected metric
  const loadSeries = async () => {
    if (!selectedMetric) return;
    setIsLoading(true);
    try {
      const urls = await resolveStorageUrls('metrics', endpoint || '', timeFilter, selectedService);
      if (urls.length === 0) {
        setSeriesData([]);
        return;
      }
      const sql = queries.fetchMetricSeries(selectedMetric, selectedService, timeFilter, urls);
      const res = await dbClient.query(sql);
      setSeriesData(res.rows);
    } catch (err) {
      console.error('Failed to query metric series:', err);
    } finally {
      setIsLoading(false);
    }
  };

  useEffect(() => {
    loadMetricList();
  }, [endpoint, selectedService, timeFilter, refreshTrigger]);

  useEffect(() => {
    loadSeries();
  }, [endpoint, selectedMetric, selectedService, timeFilter, refreshTrigger]);

  const filteredMetrics = metricList.filter((m) =>
    m.metric_name.toLowerCase().includes(searchTerm.toLowerCase())
  );

  // If search filters down the list and current selection is not in view, select first match
  useEffect(() => {
    if (searchTerm && filteredMetrics.length > 0 && !filteredMetrics.some((m) => m.metric_name === selectedMetric)) {
      setSelectedMetric(filteredMetrics[0].metric_name);
    }
  }, [searchTerm, filteredMetrics, selectedMetric]);

  const currentMeta = metricList.find((m) => m.metric_name === selectedMetric);
  const isSum = currentMeta?.metric_type === 'SUM';

  // Compute summary stats
  const values = seriesData.map((d) => Number(d.value) || 0);
  const totalPoints = seriesData.reduce((acc, d) => acc + (Number(d.point_count) || 1), 0);
  const latest = values.length > 0 ? values[values.length - 1] : 0;
  const totalSum = values.reduce((a, b) => a + b, 0);
  const avg = values.length > 0 ? totalSum / values.length : 0;
  const max = values.length > 0 ? Math.max(...values) : 0;
  const min = values.length > 0 ? Math.min(...values) : 0;

  const formatStatValue = (val: number): string => {
    if (val === null || val === undefined || isNaN(val)) return '—';
    if (val === 0) return '0';
    const abs = Math.abs(val);
    const prefix = currentMeta?.metric_unit === 'USD' || currentMeta?.metric_unit === '$' ? '$' : '';
    if (abs < 0.01) {
      return prefix + val.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 6 });
    }
    if (abs < 1) {
      return prefix + val.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 4 });
    }
    if (Number.isInteger(val)) {
      return prefix + val.toLocaleString();
    }
    return prefix + val.toLocaleString(undefined, { maximumFractionDigits: 2 });
  };

  return (
    <div className="space-y-6">
      {/* Page Title & Breadcrumb */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <div className="flex items-center gap-2 text-xs font-mono text-slate-400 mb-0.5">
            <span>Metrics</span>
            <span>/</span>
            <span className="text-indigo-400 font-semibold">Time Series Query Studio</span>
          </div>
          <h1 className="text-xl font-bold tracking-tight text-white flex items-center gap-2">
            Metrics Explorer
            <span className="text-xs px-2 py-0.5 rounded-full bg-slate-800 text-slate-300 font-mono font-normal">
              {metricList.length} Metric Series Available
            </span>
          </h1>
        </div>

        {/* Search / Filter Input */}
        <div className="relative w-full sm:w-64">
          <Search className="w-3.5 h-3.5 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
          <input
            type="text"
            placeholder="Search metrics..."
            value={searchTerm}
            onChange={(e) => setSearchTerm(e.target.value)}
            className="w-full pl-8 pr-3 py-1.5 bg-slate-900 border border-slate-800 rounded-lg text-xs text-slate-200 placeholder-slate-500 focus:outline-none focus:border-indigo-500 font-mono"
          />
        </div>
      </div>

      {/* Metric & Service Selector Toolbar (Grafana / Datadog style) */}
      <div className="flex flex-wrap items-center justify-between bg-slate-900/80 p-3 rounded-xl border border-slate-800 gap-3">
        <div className="flex flex-wrap items-center gap-3">
          {/* Service Dropdown directly in toolbar */}
          <div className="flex items-center gap-1.5 bg-slate-950 border border-slate-800 rounded-lg px-2.5 py-1.5 text-xs">
            <Server className="w-3.5 h-3.5 text-slate-400" />
            <span className="text-slate-400 font-medium">Service:</span>
            <select
              value={selectedService}
              onChange={(e) => onServiceChange(e.target.value)}
              className="bg-transparent text-slate-200 text-xs font-medium focus:outline-none cursor-pointer pr-1"
            >
              <option value="ALL" className="bg-slate-900 text-slate-200">
                All Services ({services.length})
              </option>
              {services.map((svc) => (
                <option key={svc} value={svc} className="bg-slate-900 text-slate-200">
                  {svc}
                </option>
              ))}
            </select>
          </div>

          {/* Metric Dropdown */}
          <div className="flex items-center gap-1.5">
            <label className="text-xs text-slate-400 font-medium">Metric:</label>
            <select
              value={selectedMetric}
              onChange={(e) => setSelectedMetric(e.target.value)}
              className="bg-slate-950 border border-slate-800 rounded-lg px-3 py-1.5 text-xs text-slate-200 focus:outline-none focus:border-indigo-500 font-mono"
            >
              {filteredMetrics.map((m) => (
                <option key={m.metric_name} value={m.metric_name}>
                  {m.metric_name} ({m.metric_type})
                </option>
              ))}
            </select>
          </div>

          {currentMeta && (
            <div className="flex items-center gap-2 text-[11px] font-mono">
              <span className="px-2 py-0.5 rounded bg-indigo-500/10 text-indigo-400 border border-indigo-500/20">
                Type: {currentMeta.metric_type}
              </span>
              {currentMeta.metric_unit && (
                <span className="px-2 py-0.5 rounded bg-slate-800 text-slate-300">
                  Unit: {currentMeta.metric_unit}
                </span>
              )}
            </div>
          )}
        </div>

        <button
          onClick={loadSeries}
          disabled={isLoading}
          className="flex items-center gap-1.5 px-3 py-1.5 bg-slate-800 hover:bg-slate-700 text-slate-300 rounded-lg text-xs transition disabled:opacity-50"
        >
          <RefreshCw className={`w-3.5 h-3.5 ${isLoading ? 'animate-spin' : ''}`} />
          Run Query
        </button>
      </div>

      {/* Stat Tiles */}
      <div className="grid grid-cols-2 md:grid-cols-5 gap-4">
        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-3.5">
          <div className="text-[10px] uppercase font-semibold text-slate-400 flex items-center justify-between">
            <span>Current Value</span>
            <Activity className="w-3.5 h-3.5 text-indigo-400" />
          </div>
          <div className="text-xl font-bold font-mono text-white mt-1">
            {formatStatValue(latest)}
          </div>
        </div>

        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-3.5">
          <div className="text-[10px] uppercase font-semibold text-slate-400 flex items-center justify-between">
            <span>{isSum ? 'Total Sum' : 'Average'}</span>
            <TrendingUp className="w-3.5 h-3.5 text-cyan-400" />
          </div>
          <div className="text-xl font-bold font-mono text-cyan-300 mt-1">
            {formatStatValue(isSum ? totalSum : avg)}
          </div>
        </div>

        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-3.5">
          <div className="text-[10px] uppercase font-semibold text-slate-400 flex items-center justify-between">
            <span>Maximum</span>
            <BarChart2 className="w-3.5 h-3.5 text-amber-400" />
          </div>
          <div className="text-xl font-bold font-mono text-amber-300 mt-1">
            {formatStatValue(max)}
          </div>
        </div>

        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-3.5">
          <div className="text-[10px] uppercase font-semibold text-slate-400 flex items-center justify-between">
            <span>{isSum ? 'Average / Bucket' : 'Minimum'}</span>
            <TrendingUp className="w-3.5 h-3.5 text-emerald-400" />
          </div>
          <div className="text-xl font-bold font-mono text-emerald-300 mt-1">
            {formatStatValue(isSum ? avg : min)}
          </div>
        </div>

        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-3.5">
          <div className="text-[10px] uppercase font-semibold text-slate-400 flex items-center justify-between">
            <span>Data Points</span>
            <Hash className="w-3.5 h-3.5 text-purple-400" />
          </div>
          <div className="text-xl font-bold font-mono text-purple-300 mt-1">
            {totalPoints.toLocaleString()}
          </div>
        </div>
      </div>

      {/* Main Chart Card */}
      <div className="bg-slate-900 border border-slate-800 rounded-xl p-4 shadow-sm">
        <MetricTimeSeries
          metricName={selectedMetric}
          data={seriesData}
        />
      </div>
    </div>
  );
};
