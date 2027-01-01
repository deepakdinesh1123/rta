import React, { useState, useEffect } from 'react';
import { runLogs, tableToObjects, timeFilterToTimeRange, TimeRangeFilter } from '@/db/queryClient';
import { LogRecordRow } from '@/types/telemetry';
import { Search, RefreshCw, ChevronRight, ChevronDown, ExternalLink } from 'lucide-react';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { cn } from '@/lib/utils';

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

function getSeverityVariant(sev: string): 'destructive' | 'warning' | 'info' | 'secondary' {
  switch (sev.toUpperCase()) {
    case 'ERROR':
    case 'FATAL':
      return 'destructive';
    case 'WARN':
      return 'warning';
    case 'INFO':
      return 'info';
    default:
      return 'secondary';
  }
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
      const timeRange = timeFilterToTimeRange(timeFilter);
      const svcs = selectedService && selectedService !== 'ALL' ? [selectedService] : undefined;
      const severity = severityFilter !== 'ALL' ? [severityFilter] : undefined;

      const [table, sevTable] = await Promise.all([
        runLogs({
          time_range: timeRange,
          services: svcs,
          severity,
          search_query: searchQuery.trim() || undefined,
          trace_id: traceFilter.trim() || undefined,
          limit: 250,
        }),
        runLogs({
          time_range: timeRange,
          services: svcs,
          aggregate_by: 'severity',
        }),
      ]);

      setLogs(tableToObjects<LogRecordRow>(table));
      const sevRows = tableToObjects<{ severity_text: string; count: number }>(sevTable);
      const counts: Record<string, number> = {};
      sevRows.forEach((r) => {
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

  const totalLogsCount = Object.values(severityCounts).reduce((a, b) => a + b, 0);

  const severityTiles = [
    { key: 'ALL', label: 'All Logs', count: totalLogsCount, accent: 'text-foreground' },
    { key: 'ERROR', label: 'Error', count: severityCounts['ERROR'] || 0, accent: 'text-red-400' },
    { key: 'WARN', label: 'Warn', count: severityCounts['WARN'] || 0, accent: 'text-amber-400' },
    { key: 'INFO', label: 'Info', count: severityCounts['INFO'] || 0, accent: 'text-sky-400' },
  ];

  return (
    <div className="space-y-4">
      {/* Header */}
      <div className="flex items-center gap-2.5">
        <h1 className="text-base font-semibold tracking-tight text-foreground">Logs</h1>
        <Badge variant="secondary" className="tabular-nums">
          {logs.length}
        </Badge>
      </div>

      {/* Severity Filter Strip */}
      <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
        {severityTiles.map((tile) => {
          const active = severityFilter === tile.key;
          return (
            <button
              key={tile.key}
              onClick={() => setSeverityFilter(tile.key)}
              className={cn(
                'text-left rounded-md border bg-card p-3 transition-colors cursor-pointer',
                active ? 'border-primary bg-primary/5' : 'border-border hover:border-input'
              )}
            >
              <div className="text-[11px] text-muted-foreground">{tile.label}</div>
              <div className={cn('mt-1 text-lg font-semibold font-mono tabular-nums', tile.accent)}>
                {tile.count.toLocaleString()}
              </div>
            </button>
          );
        })}
      </div>

      {/* Search & Filter Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2.5 rounded-md border border-border bg-card px-3 py-2">
        <form onSubmit={handleSearchSubmit} className="flex-1 min-w-[240px] flex items-center gap-2">
          <div className="relative flex-1">
            <Search className="h-3.5 w-3.5 text-muted-foreground absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
            <Input
              type="text"
              placeholder="Search log body, trace ID, or service..."
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              className="pl-8 h-7 font-mono"
            />
          </div>
          <Button type="submit" size="sm">
            Search
          </Button>
        </form>

        <div className="flex items-center gap-2">
          {traceFilter && (
            <Badge variant="default" className="gap-1 py-1">
              trace:{traceFilter.slice(0, 10)}…
              <button
                onClick={() => setTraceFilter('')}
                className="ml-0.5 hover:text-foreground cursor-pointer"
                title="Clear trace filter"
              >
                ×
              </button>
            </Badge>
          )}

          <Select value={selectedService} onValueChange={onServiceChange}>
            <SelectTrigger className="w-[160px] h-7">
              <SelectValue placeholder="All Services" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="ALL">All Services</SelectItem>
              {services.map((s) => (
                <SelectItem key={s} value={s}>
                  {s}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>

          <Button variant="outline" size="icon" onClick={loadLogs} disabled={isLoading} title="Refresh logs">
            <RefreshCw className={`h-3.5 w-3.5 ${isLoading ? 'animate-spin' : ''}`} />
          </Button>
        </div>
      </div>

      {/* Log Stream */}
      <Card className="overflow-hidden">
        <CardHeader className="py-2">
          <CardTitle>Log Stream</CardTitle>
          <span className="text-[11px] font-mono tabular-nums text-muted-foreground">
            {logs.length} rows
          </span>
        </CardHeader>

        {logs.length === 0 ? (
          <CardContent className="py-10 text-center text-xs text-muted-foreground">
            {isLoading ? 'Loading logs...' : 'No log records matching current filters.'}
          </CardContent>
        ) : (
          <div className="divide-y divide-border/60 font-mono text-xs max-h-[620px] overflow-y-auto">
            {logs.map((log, idx) => {
              const isExpanded = expandedLogIndex === idx;
              return (
                <div key={idx} className="hover:bg-accent/40 transition-colors">
                  <div
                    onClick={() => setExpandedLogIndex(isExpanded ? null : idx)}
                    className="px-3 py-2 flex items-start gap-2.5 cursor-pointer select-none"
                  >
                    <span className="text-muted-foreground mt-0.5 shrink-0">
                      {isExpanded ? (
                        <ChevronDown className="h-3.5 w-3.5 text-primary" />
                      ) : (
                        <ChevronRight className="h-3.5 w-3.5" />
                      )}
                    </span>

                    <span className="text-muted-foreground shrink-0 whitespace-nowrap text-[11px] tabular-nums">
                      {log.formatted_time || '—'}
                    </span>

                    <Badge variant={getSeverityVariant(log.severity_text)} className="shrink-0 uppercase">
                      {log.severity_text}
                    </Badge>

                    <Badge variant="outline" className="shrink-0">
                      {log.service_name}
                    </Badge>

                    <span className="text-foreground break-all line-clamp-2 flex-1">
                      {log.body_string || log.body_json || '(empty)'}
                    </span>

                    {log.trace_id && onNavigateToTrace && (
                      <Button
                        variant="ghost"
                        size="xs"
                        className="shrink-0"
                        onClick={(e) => {
                          e.stopPropagation();
                          onNavigateToTrace(log.trace_id!);
                        }}
                      >
                        <ExternalLink className="h-3 w-3" />
                        Trace
                      </Button>
                    )}
                  </div>

                  {isExpanded && (
                    <div className="px-9 pb-3 pt-2 bg-background border-t border-border/60 space-y-2.5 text-[11px]">
                      {log.body_json && (
                        <div>
                          <div className="text-[10px] font-sans font-medium text-muted-foreground mb-1">
                            JSON Body
                          </div>
                          <pre className="p-2.5 rounded-sm bg-card border border-border text-foreground overflow-x-auto leading-relaxed">
                            {(() => {
                              try {
                                return JSON.stringify(JSON.parse(log.body_json), null, 2);
                              } catch {
                                return log.body_json;
                              }
                            })()}
                          </pre>
                        </div>
                      )}

                      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                        <div>
                          <div className="text-[10px] font-sans font-medium text-muted-foreground mb-1">
                            Log Attributes
                          </div>
                          <pre className="p-2 rounded-sm bg-card border border-border text-muted-foreground overflow-x-auto text-[10px]">
                            {log.log_attributes_json || '{}'}
                          </pre>
                        </div>
                        <div>
                          <div className="text-[10px] font-sans font-medium text-muted-foreground mb-1">
                            Resource Attributes
                          </div>
                          <pre className="p-2 rounded-sm bg-card border border-border text-muted-foreground overflow-x-auto text-[10px]">
                            {log.resource_attributes_json || '{}'}
                          </pre>
                        </div>
                      </div>

                      {log.trace_id && (
                        <div className="flex items-center gap-4 text-[10px] text-muted-foreground">
                          <span>
                            trace_id: <span className="text-foreground">{log.trace_id}</span>
                          </span>
                          {log.span_id && (
                            <span>
                              span_id: <span className="text-foreground">{log.span_id}</span>
                            </span>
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
      </Card>
    </div>
  );
};
