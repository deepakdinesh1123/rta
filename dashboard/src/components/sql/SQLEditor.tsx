import React, { useState } from 'react';
import { dbClient, QueryResult } from '../../db/mosaic';
import { Play, Clock, Hash, AlertCircle, Database, Copy, Check } from 'lucide-react';

interface SQLEditorProps {
  bucket: string;
}

const TEMPLATE_QUERIES = [
  {
    name: 'RED Metrics',
    sql: (bucket: string) =>
      `SELECT 
  service_name,
  count(*) AS total_spans,
  count(CASE WHEN status_code = 'ERROR' THEN 1 END) AS error_spans,
  round(count(CASE WHEN status_code = 'ERROR' THEN 1 END) * 100.0 / count(*), 2) AS error_rate_pct,
  round(avg(duration_nano) / 1000000.0, 2) AS avg_duration_ms,
  round(quantile_cont(duration_nano, 0.95) / 1000000.0, 2) AS p95_ms,
  round(quantile_cont(duration_nano, 0.99) / 1000000.0, 2) AS p99_ms
FROM read_parquet('s3://${bucket}/traces/**/*.parquet')
GROUP BY service_name
ORDER BY total_spans DESC;`,
  },
  {
    name: 'Top 10 Slowest Spans',
    sql: (bucket: string) =>
      `SELECT 
  service_name, 
  span_name, 
  round(duration_nano / 1000000.0, 2) AS duration_ms, 
  status_code,
  trace_id 
FROM read_parquet('s3://${bucket}/traces/**/*.parquet') 
ORDER BY duration_nano DESC 
LIMIT 10;`,
  },
  {
    name: 'Metrics Summary',
    sql: (bucket: string) =>
      `SELECT 
  service_name, 
  metric_name, 
  count(*) AS data_points, 
  round(avg(coalesce(value_double, cast(value_int AS DOUBLE))), 2) AS avg_value,
  round(max(coalesce(value_double, cast(value_int AS DOUBLE))), 2) AS max_value
FROM read_parquet('s3://${bucket}/metrics/**/*.parquet') 
GROUP BY service_name, metric_name
ORDER BY data_points DESC;`,
  },
  {
    name: '5s Throughput Buckets',
    sql: (bucket: string) =>
      `SELECT 
  time_bucket(INTERVAL '5 seconds', to_timestamp(start_time_unix_nano / 1000000000.0)) AS time_window,
  service_name,
  count(*) AS span_count,
  round(avg(duration_nano) / 1000000.0, 2) AS avg_duration_ms
FROM read_parquet('s3://${bucket}/traces/**/*.parquet')
GROUP BY 1, 2
ORDER BY 1 DESC
LIMIT 20;`,
  },
];

export const SQLEditor: React.FC<SQLEditorProps> = ({ bucket }) => {
  const [sql, setSql] = useState(TEMPLATE_QUERIES[0].sql(bucket));
  const [result, setResult] = useState<QueryResult | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [isExecuting, setIsExecuting] = useState(false);
  const [copied, setCopied] = useState(false);

  const handleExecute = async () => {
    setIsExecuting(true);
    setError(null);
    try {
      const res = await dbClient.query(sql);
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
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <div className="space-y-6">
      {/* Title */}
      <div>
        <div className="flex items-center gap-2 text-xs font-mono text-slate-400 mb-0.5">
          <span>SQL Studio</span>
          <span>/</span>
          <span className="text-indigo-400 font-semibold">Vector Query Studio</span>
        </div>
        <h1 className="text-xl font-bold tracking-tight text-white flex items-center gap-2">
          Interactive SQL Console
          <span className="text-xs px-2 py-0.5 rounded-full bg-slate-800 text-slate-300 font-mono font-normal">
            Real-Time SQL Analytics
          </span>
        </h1>
      </div>

      {/* Editor & Templates */}
      <div className="bg-slate-900 border border-slate-800 rounded-xl p-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-xs text-slate-400 font-semibold uppercase tracking-wider">
              Templates:
            </span>
            {TEMPLATE_QUERIES.map((t) => (
              <button
                key={t.name}
                onClick={() => setSql(t.sql(bucket))}
                className="px-2.5 py-1 bg-slate-800 hover:bg-slate-700 text-slate-300 rounded-lg text-xs font-medium transition"
              >
                {t.name}
              </button>
            ))}
          </div>

          <div className="flex items-center gap-2">
            <button
              onClick={handleCopySQL}
              className="p-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 text-slate-300 text-xs transition"
              title="Copy SQL Query"
            >
              {copied ? <Check className="w-3.5 h-3.5 text-emerald-400" /> : <Copy className="w-3.5 h-3.5" />}
            </button>

            <button
              onClick={handleExecute}
              disabled={isExecuting}
              className="flex items-center gap-1.5 px-4 py-1.5 bg-indigo-600 hover:bg-indigo-500 text-white font-medium rounded-lg text-xs transition shadow-sm disabled:opacity-50"
            >
              <Play className={`w-3.5 h-3.5 fill-current ${isExecuting ? 'animate-pulse' : ''}`} />
              Run Query
            </button>
          </div>
        </div>

        <textarea
          value={sql}
          onChange={(e) => setSql(e.target.value)}
          rows={7}
          className="w-full bg-slate-950 border border-slate-800 rounded-lg p-3 font-mono text-xs text-indigo-200 focus:outline-none focus:border-indigo-500 leading-relaxed resize-y"
          placeholder="SELECT * FROM read_parquet('s3://rta-telemetry/traces/**/*.parquet') LIMIT 10;"
        />
      </div>

      {/* Error Display */}
      {error && (
        <div className="bg-rose-500/10 border border-rose-500/20 text-rose-300 p-4 rounded-xl flex items-start gap-2.5 text-xs font-mono">
          <AlertCircle className="w-4 h-4 text-rose-400 shrink-0 mt-0.5" />
          <div className="overflow-x-auto">{error}</div>
        </div>
      )}

      {/* Results Table */}
      {result && (
        <div className="bg-slate-900 border border-slate-800 rounded-xl overflow-hidden shadow-sm">
          {/* Result Info Header */}
          <div className="px-4 py-2.5 bg-slate-950/60 border-b border-slate-800 flex items-center justify-between text-xs text-slate-400 font-mono">
            <div className="flex items-center gap-4">
              <span className="flex items-center gap-1">
                <Hash className="w-3.5 h-3.5" /> {result.rowCount} rows
              </span>
              <span className="flex items-center gap-1">
                <Clock className="w-3.5 h-3.5" /> {result.executionMs.toFixed(1)} ms execution
              </span>
            </div>
            <span className="text-[10px] text-slate-500">Vector Query Results</span>
          </div>

          <div className="overflow-x-auto max-h-[500px] overflow-y-auto">
            <table className="w-full text-left text-xs border-collapse">
              <thead>
                <tr className="border-b border-slate-800 bg-slate-950/40 text-[11px] font-semibold text-slate-400 uppercase tracking-wider font-mono">
                  {result.columns.map((col) => (
                    <th key={col.name} className="py-2.5 px-4 whitespace-nowrap">
                      {col.name}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/60 font-mono">
                {result.rows.map((row, rIdx) => (
                  <tr key={rIdx} className="hover:bg-slate-800/40 transition">
                    {result.columns.map((col) => (
                      <td
                        key={col.name}
                        className="py-2 px-4 whitespace-nowrap text-slate-300 text-[11px]"
                      >
                        {row[col.name] !== null && row[col.name] !== undefined ? String(row[col.name]) : '—'}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  );
};
