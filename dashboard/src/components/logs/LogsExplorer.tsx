import React, { useState, useEffect } from 'react';
import { dbClient } from '../../db/mosaic';
import { queries, TimeRangeFilter } from '../../db/queries';
import { resolveStorageUrls } from '../../db/sources';
import { LogRecordRow } from '../../types/telemetry';
import {
  FileText,
  Search,
  Filter,
  RefreshCw,
  AlertCircle,
  AlertTriangle,
  Info,
  ChevronRight,
  ChevronDown,
  Layers,
  ExternalLink,
  Code2,
} from 'lucide-react';

interface LogsExplorerProps {
  endpoint?: string;
  services: string[];
  selectedService: string;
  onServiceChange: (service: string) => void;
  bucket?: string;
  timeFilter?: TimeRangeFilter;
  refreshTrigger: number;
  initialTraceId?: string | null;
  onNavigateToTrace?: (traceId: string) => void;
}

export const LogsExplorer: React.FC<LogsExplorerProps> = ({
  endpoint,
  services,
  selectedService,
  onServiceChange,
  timeFilter,
  refreshTrigger,
  initialTraceId,
  onNavigateToTrace,
}) => {
  const [logs, setLogs] = useState<LogRecordRow[]>([]);
  const [severityFilter, setSeverityFilter] = useState<string>('ALL');
  const [searchQuery, setSearchQuery] = useState('');
  const [traceFilter, setTraceFilter] = useState<string>(initialTraceId || '');
  const [severityCounts, setSeverityCounts] = useState<Record<string, number>>({});
  const [expandedLogIndex, setExpandedLogIndex] = useState<number | null>(null);
  const [isLoading, setIsLoading] = useState(false);

  useEffect(() => {
    if (initialTraceId) {
      setTraceFilter(initialTraceId);
    }
  }, [initialTraceId]);

  const loadLogs = async () => {
    setIsLoading(true);
    try {
      const urls = await resolveStorageUrls('logs', endpoint || '', timeFilter, selectedService);
      if (urls.length === 0) {
        setLogs([]);
        setSeverityCounts({});
        return;
      }

      const sql = queries.fetchLogSummaries(
        {
          service: selectedService,
          severity: severityFilter,
          search: searchQuery,
          traceId: traceFilter,
          limit: 250,
        },
        timeFilter,
        urls
      );
      const res = await dbClient.query<LogRecordRow>(sql);
      setLogs(res.rows);

      // Load severity breakdown
      const sevSql = queries.fetchLogSeverityDistribution(selectedService, timeFilter, urls);
      const sevRes = await dbClient.query<{ severity_text: string; count: number }>(sevSql);
      const counts: Record<string, number> = {};
      sevRes.rows.forEach((r) => {
        counts[r.severity_text] = Number(r.count);
      });
      setSeverityCounts(counts);
    } catch (err) {
      console.error('Failed to load logs:', err);
    } finally {
      setIsLoading(false);
    }
  };

  useEffect(() => {
    loadLogs();
  }, [endpoint, selectedService, severityFilter, traceFilter, timeFilter, refreshTrigger]);

  const handleSearchSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    loadLogs();
  };

  const getSeverityBadgeClass = (sev: string) => {
    switch (sev.toUpperCase()) {
      case 'ERROR':
      case 'FATAL':
        return 'bg-rose-500/10 text-rose-400 border border-rose-500/20';
      case 'WARN':
        return 'bg-amber-500/10 text-amber-400 border border-amber-500/20';
      case 'INFO':
        return 'bg-sky-500/10 text-sky-400 border border-sky-500/20';
      case 'DEBUG':
      case 'TRACE':
        return 'bg-slate-500/10 text-slate-400 border border-slate-500/20';
      default:
        return 'bg-slate-800 text-slate-300';
    }
  };

  const totalLogsCount = Object.values(severityCounts).reduce((a, b) => a + b, 0);

  return (
    <div className="space-y-4">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <div className="flex items-center gap-2 text-xs font-mono text-slate-400 mb-0.5">
            <span>Logs</span>
            <span>/</span>
            <span className="text-indigo-400 font-semibold">Structured Log Stream</span>
          </div>
          <h1 className="text-xl font-bold tracking-tight text-white flex items-center gap-2">
            Log Explorer & Correlation
            <span className="text-xs px-2 py-0.5 rounded-full bg-slate-800 text-slate-300 font-mono font-normal">
              {logs.length} Lines Displayed
            </span>
          </h1>
        </div>
      </div>

      {/* Severity Volume Bar */}
      <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
        <div
          onClick={() => setSeverityFilter('ALL')}
          className={`cursor-pointer bg-slate-900/60 border rounded-xl p-3 transition-all ${
            severityFilter === 'ALL' ? 'border-indigo-500/50 bg-indigo-500/5 ring-1 ring-indigo-500/30' : 'border-slate-800/80 hover:border-slate-700'
          }`}
        >
          <div className="text-[11px] font-mono text-slate-400">TOTAL LOGS</div>
          <div className="text-xl font-bold text-white mt-1 font-mono">
            {totalLogsCount > 1000 ? `${(totalLogsCount / 1000).toFixed(1)}k` : totalLogsCount}
          </div>
        </div>

        <div
          onClick={() => setSeverityFilter('ERROR')}
          className={`cursor-pointer bg-slate-900/60 border rounded-xl p-3 transition-all ${
            severityFilter === 'ERROR' ? 'border-rose-500/50 bg-rose-500/5 ring-1 ring-rose-500/30' : 'border-slate-800/80 hover:border-slate-700'
          }`}
        >
          <div className="text-[11px] font-mono text-rose-400 flex items-center gap-1.5">
            <AlertCircle className="w-3.5 h-3.5" />
            ERRORS
          </div>
          <div className="text-xl font-bold text-rose-400 mt-1 font-mono">
            {severityCounts['ERROR'] || 0}
          </div>
        </div>

        <div
          onClick={() => setSeverityFilter('WARN')}
          className={`cursor-pointer bg-slate-900/60 border rounded-xl p-3 transition-all ${
            severityFilter === 'WARN' ? 'border-amber-500/50 bg-amber-500/5 ring-1 ring-amber-500/30' : 'border-slate-800/80 hover:border-slate-700'
          }`}
        >
          <div className="text-[11px] font-mono text-amber-400 flex items-center gap-1.5">
            <AlertTriangle className="w-3.5 h-3.5" />
            WARNINGS
          </div>
          <div className="text-xl font-bold text-amber-400 mt-1 font-mono">
            {severityCounts['WARN'] || 0}
          </div>
        </div>

        <div
          onClick={() => setSeverityFilter('INFO')}
          className={`cursor-pointer bg-slate-900/60 border rounded-xl p-3 transition-all ${
            severityFilter === 'INFO' ? 'border-sky-500/50 bg-sky-500/5 ring-1 ring-sky-500/30' : 'border-slate-800/80 hover:border-slate-700'
          }`}
        >
          <div className="text-[11px] font-mono text-sky-400 flex items-center gap-1.5">
            <Info className="w-3.5 h-3.5" />
            INFO
          </div>
          <div className="text-xl font-bold text-sky-400 mt-1 font-mono">
            {severityCounts['INFO'] || 0}
          </div>
        </div>
      </div>

      {/* Filter and Search Bar */}
      <div className="bg-slate-900/80 border border-slate-800/80 rounded-xl p-3 flex flex-wrap items-center justify-between gap-3 shadow-lg backdrop-blur">
        <form onSubmit={handleSearchSubmit} className="flex-1 min-w-[280px] relative">
          <Search className="w-4 h-4 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
          <input
            type="text"
            placeholder="Search log messages, trace IDs, JSON fields (e.g. 504, timeout, usr_123)..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            className="w-full pl-9 pr-4 py-1.5 bg-slate-950/80 border border-slate-700/80 rounded-lg text-xs font-mono text-white placeholder-slate-500 focus:outline-none focus:border-indigo-500"
          />
        </form>

        <div className="flex items-center gap-2">
          {traceFilter && (
            <div className="flex items-center gap-1.5 px-2.5 py-1 bg-indigo-500/10 border border-indigo-500/30 rounded-lg text-xs font-mono text-indigo-300">
              <span className="text-[10px] text-indigo-400">Trace:</span>
              <span>{traceFilter.slice(0, 10)}...</span>
              <button
                onClick={() => setTraceFilter('')}
                className="ml-1 hover:text-white"
                title="Clear Trace Filter"
              >
                ×
              </button>
            </div>
          )}

          <select
            value={selectedService}
            onChange={(e) => onServiceChange(e.target.value)}
            className="bg-slate-950/80 border border-slate-700/80 rounded-lg px-2.5 py-1.5 text-xs font-mono text-slate-200 focus:outline-none focus:border-indigo-500"
          >
            <option value="ALL">All Services</option>
            {services.map((s) => (
              <option key={s} value={s}>
                {s}
              </option>
            ))}
          </select>

          <button
            onClick={loadLogs}
            disabled={isLoading}
            className="p-1.5 bg-slate-800/80 hover:bg-slate-700 border border-slate-700 rounded-lg text-slate-300 transition-colors"
            title="Refresh Logs"
          >
            <RefreshCw className={`w-4 h-4 ${isLoading ? 'animate-spin text-indigo-400' : ''}`} />
          </button>
        </div>
      </div>

      {/* Log Stream Table */}
      <div className="bg-slate-900/80 border border-slate-800/80 rounded-xl overflow-hidden shadow-xl">
        <div className="px-4 py-2 border-b border-slate-800/80 flex items-center justify-between text-xs font-mono text-slate-400">
          <span>EVENT STREAM</span>
          <span>{logs.length} MATCHING EVENTS</span>
        </div>

        {logs.length === 0 ? (
          <div className="p-12 text-center text-slate-500 font-mono text-xs">
            No log records found matching the current criteria.
          </div>
        ) : (
          <div className="divide-y divide-slate-800/60 font-mono text-xs max-h-[640px] overflow-y-auto">
            {logs.map((log, idx) => {
              const isExpanded = expandedLogIndex === idx;
              return (
                <div key={idx} className="group hover:bg-slate-800/30 transition-colors">
                  <div
                    onClick={() => setExpandedLogIndex(isExpanded ? null : idx)}
                    className="p-3 flex items-start gap-3 cursor-pointer select-none"
                  >
                    <span className="text-slate-500 mt-0.5">
                      {isExpanded ? (
                        <ChevronDown className="w-3.5 h-3.5 text-indigo-400" />
                      ) : (
                        <ChevronRight className="w-3.5 h-3.5 group-hover:text-slate-300" />
                      )}
                    </span>

                    <span className="text-slate-400 shrink-0 whitespace-nowrap text-[11px]">
                      {log.formatted_time || 'Just now'}
                    </span>

                    <span
                      className={`px-2 py-0.5 rounded text-[10px] font-semibold shrink-0 uppercase ${getSeverityBadgeClass(
                        log.severity_text
                      )}`}
                    >
                      {log.severity_text}
                    </span>

                    <span className="px-2 py-0.5 rounded bg-slate-800/80 text-slate-300 text-[10px] shrink-0 border border-slate-700/50">
                      {log.service_name}
                    </span>

                    <span className="text-slate-200 break-all line-clamp-2 flex-1">
                      {log.body_string || log.body_json || '(Empty body)'}
                    </span>

                    {log.trace_id && (
                      <div className="flex items-center gap-1.5 shrink-0 ml-2">
                        {onNavigateToTrace && (
                          <button
                            onClick={(e) => {
                              e.stopPropagation();
                              onNavigateToTrace(log.trace_id!);
                            }}
                            className="flex items-center gap-1 px-2 py-0.5 bg-indigo-500/10 hover:bg-indigo-500/20 text-indigo-300 border border-indigo-500/30 rounded text-[10px] transition-colors"
                            title="Jump to Trace Waterfall"
                          >
                            <ExternalLink className="w-3 h-3" />
                            <span>Trace</span>
                          </button>
                        )}
                      </div>
                    )}
                  </div>

                  {/* Expanded Detail Panel */}
                  {isExpanded && (
                    <div className="px-9 pb-3 pt-1 bg-slate-950/40 border-t border-slate-850 space-y-2 text-[11px]">
                      {log.body_json && (
                        <div>
                          <div className="text-[10px] text-slate-400 font-semibold mb-1 flex items-center gap-1">
                            <Code2 className="w-3 h-3 text-indigo-400" />
                            PARSED JSON BODY:
                          </div>
                          <pre className="p-2.5 rounded-lg bg-slate-900 border border-slate-800 text-indigo-200 overflow-x-auto text-[11px] leading-relaxed">
                            {JSON.stringify(JSON.parse(log.body_json), null, 2)}
                          </pre>
                        </div>
                      )}

                      <div className="grid grid-cols-1 md:grid-cols-2 gap-3 pt-1">
                        <div>
                          <div className="text-[10px] text-slate-400 font-semibold mb-1">
                            LOG ATTRIBUTES:
                          </div>
                          <pre className="p-2 rounded-lg bg-slate-900/60 border border-slate-800 text-slate-300 overflow-x-auto text-[10px]">
                            {log.log_attributes_json || '{}'}
                          </pre>
                        </div>
                        <div>
                          <div className="text-[10px] text-slate-400 font-semibold mb-1">
                            RESOURCE ATTRIBUTES:
                          </div>
                          <pre className="p-2 rounded-lg bg-slate-900/60 border border-slate-800 text-slate-300 overflow-x-auto text-[10px]">
                            {log.resource_attributes_json || '{}'}
                          </pre>
                        </div>
                      </div>

                      {log.trace_id && (
                        <div className="pt-1 flex items-center gap-4 text-[10px] text-slate-400 font-mono">
                          <div>
                            <span className="text-slate-500">Trace ID: </span>
                            <span className="text-indigo-400">{log.trace_id}</span>
                          </div>
                          {log.span_id && (
                            <div>
                              <span className="text-slate-500">Span ID: </span>
                              <span className="text-slate-300">{log.span_id}</span>
                            </div>
                          )}
                        </div>
                      )}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
};

