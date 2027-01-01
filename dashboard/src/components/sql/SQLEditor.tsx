import React, { useState } from 'react';
import { dbClient, QueryResult } from '@/db/mosaic';
import { Play, AlertCircle, Copy, Check } from 'lucide-react';
import { TimeRangeFilter } from '@/db/queryClient';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';

interface SQLEditorProps {
  endpoint?: string;
  bucket?: string;
  timeFilter?: TimeRangeFilter;
}

const TEMPLATE_QUERIES = [
  {
    name: 'RED Metrics',
    sql: () =>
      `SELECT
  service_name,
  count(*) AS total_spans,
  count(CASE WHEN status_code = 'ERROR' THEN 1 END) AS error_spans,
  round(count(CASE WHEN status_code = 'ERROR' THEN 1 END) * 100.0 / count(*), 2) AS error_rate_pct,
  round(avg(duration_nano) / 1000000.0, 2) AS avg_duration_ms,
  round(quantile_cont(duration_nano, 0.95) / 1000000.0, 2) AS p95_ms,
  round(quantile_cont(duration_nano, 0.99) / 1000000.0, 2) AS p99_ms
FROM rta_lake.traces
WHERE to_timestamp(start_time_unix_nano / 1000000000.0) >= now()::TIMESTAMP - INTERVAL '24 hours'
GROUP BY service_name
ORDER BY total_spans DESC;`,
  },
  {
    name: 'Slowest Spans',
    sql: () =>
      `SELECT
  service_name,
  span_name,
  round(duration_nano / 1000000.0, 2) AS duration_ms,
  status_code,
  trace_id
FROM rta_lake.traces
WHERE to_timestamp(start_time_unix_nano / 1000000000.0) >= now()::TIMESTAMP - INTERVAL '24 hours'
ORDER BY duration_nano DESC
LIMIT 20;`,
  },
  {
    name: 'Metrics Summary',
    sql: () =>
      `SELECT
  service_name,
  metric_name,
  count(*) AS data_points,
  round(avg(coalesce(value_double, cast(value_int AS DOUBLE))), 2) AS avg_value,
  round(max(coalesce(value_double, cast(value_int AS DOUBLE))), 2) AS max_value
FROM rta_lake.metrics
WHERE to_timestamp(time_unix_nano / 1000000000.0) >= now()::TIMESTAMP - INTERVAL '24 hours'
GROUP BY service_name, metric_name
ORDER BY data_points DESC;`,
  },
  {
    name: 'Recent Errors (Logs)',
    sql: () =>
      `SELECT
  to_timestamp(timestamp_unix_nano / 1000000000.0) AS ts,
  service_name,
  severity_text,
  body_string,
  trace_id
FROM rta_lake.logs
WHERE severity_text = 'ERROR'
  AND to_timestamp(timestamp_unix_nano / 1000000000.0) >= now()::TIMESTAMP - INTERVAL '24 hours'
ORDER BY timestamp_unix_nano DESC
LIMIT 50;`,
  },
];

function formatCellValue(val: any): string {
  if (val === null || val === undefined) return '—';
  if (typeof val === 'bigint') return val.toLocaleString();
  if (typeof val === 'number') {
    return Number.isInteger(val) ? val.toLocaleString() : String(val);
  }
  if (
    (ArrayBuffer.isView(val) && val.byteLength === 16) ||
    (Array.isArray(val) && val.length === 4 && typeof val[0] === 'number')
  ) {
    const view = ArrayBuffer.isView(val)
      ? new DataView(val.buffer, val.byteOffset, 16)
      : new DataView(new Uint32Array(val).buffer);
    const big = (view.getBigInt64(8, true) << 64n) | view.getBigUint64(0, true);
    const num = Number(big);
    return (Number.isSafeInteger(num) ? num : big).toLocaleString();
  }
  return String(val);
}

export const SQLEditor: React.FC<SQLEditorProps> = ({ timeFilter }) => {
  const [sql, setSql] = useState(TEMPLATE_QUERIES[0].sql());
  const [result, setResult] = useState<QueryResult | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [isExecuting, setIsExecuting] = useState(false);
  const [copied, setCopied] = useState(false);

  const handleExecute = async () => {
    setIsExecuting(true);
    setError(null);
    try {
      const res = await dbClient.query(sql, timeFilter);
      setResult(res);
    } catch (err: any) {
      setError(err?.message || String(err));
    } finally {
      setIsExecuting(false);
    }
  };

  const handleCopySQL = () => {
    navigator.clipboard.writeText(sql);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <h1 className="text-base font-semibold tracking-tight text-foreground">SQL Studio</h1>
          <Badge variant="outline">rta_lake.traces · metrics · logs</Badge>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          {TEMPLATE_QUERIES.map((tpl) => (
            <Button
              key={tpl.name}
              variant="outline"
              size="xs"
              onClick={() => setSql(tpl.sql())}
            >
              {tpl.name}
            </Button>
          ))}
        </div>
      </div>

      {/* Editor Card */}
      <Card className="overflow-hidden">
        <CardHeader className="py-2">
          <CardTitle className="font-mono text-[11px] text-muted-foreground">
            DuckDB Read-Only Query
          </CardTitle>
          <div className="flex items-center gap-2">
            <Button variant="ghost" size="xs" onClick={handleCopySQL}>
              {copied ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
              {copied ? 'Copied' : 'Copy'}
            </Button>
            <Button size="xs" onClick={handleExecute} disabled={isExecuting}>
              <Play className="h-3 w-3 fill-current" />
              {isExecuting ? 'Running...' : 'Run (⌘↵)'}
            </Button>
          </div>
        </CardHeader>

        <textarea
          value={sql}
          onChange={(e) => setSql(e.target.value)}
          onKeyDown={(e) => {
            if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
              e.preventDefault();
              handleExecute();
            }
          }}
          rows={9}
          spellCheck={false}
          className="w-full bg-background p-3.5 font-mono text-xs text-foreground leading-relaxed focus:outline-none resize-y"
          placeholder="SELECT * FROM rta_lake.traces LIMIT 10;"
        />
      </Card>

      {error && (
        <div className="rounded-md border border-red-500/30 bg-red-500/10 p-3 flex items-start gap-2 text-xs text-red-300 font-mono">
          <AlertCircle className="h-4 w-4 text-red-400 shrink-0 mt-0.5" />
          <span className="break-all">{error}</span>
        </div>
      )}

      {result && (
        <Card className="overflow-hidden">
          <CardHeader className="py-2">
            <CardTitle>Results</CardTitle>
            <div className="flex items-center gap-2 text-[11px] font-mono tabular-nums text-muted-foreground">
              <span>{result.rowCount.toLocaleString()} rows</span>
              <span>·</span>
              <span>{result.executionMs} ms</span>
            </div>
          </CardHeader>

          {result.rows.length === 0 ? (
            <CardContent className="py-8 text-center text-xs text-muted-foreground">
              Query returned 0 rows.
            </CardContent>
          ) : (
            <div className="max-h-[460px] overflow-auto">
              <Table>
                <TableHeader>
                  <TableRow className="hover:bg-transparent">
                    {result.columns.map((col) => (
                      <TableHead key={col.name} className="font-mono">
                        {col.name}
                      </TableHead>
                    ))}
                  </TableRow>
                </TableHeader>
                <TableBody className="font-mono tabular-nums">
                  {result.rows.map((row, rIdx) => (
                    <TableRow key={rIdx}>
                      {result.columns.map((col) => (
                        <TableCell key={col.name} className="text-foreground whitespace-nowrap max-w-[320px] truncate">
                          {formatCellValue(row[col.name])}
                        </TableCell>
                      ))}
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </Card>
      )}
    </div>
  );
};
