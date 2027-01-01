import * as arrow from 'apache-arrow';
import { DEFAULT_BACKEND_URL } from '../config';

export interface TimeRange {
  start_time_unix_nano: number;
  end_time_unix_nano: number;
}

export interface TimeRangeFilter {
  preset: string;
  customStart?: string | null;
  customEnd?: string | null;
  bucketInterval?: string | null;
  durationSeconds?: number | null;
}

export interface TracesQueryRequest {
  time_range: TimeRange;
  services?: string[];
  trace_id?: string;
  search_query?: string;
  min_duration_nano?: number;
  max_duration_nano?: number;
  status_code?: 'OK' | 'ERROR' | 'UNSET';
  aggregate_by?: 'latency' | 'summary' | 'services' | 'throughput' | 'operations';
  step_seconds?: number;
  limit?: number;
}

export interface MetricsQueryRequest {
  time_range: TimeRange;
  metric_name?: string;
  services?: string[];
  aggregation?: 'avg' | 'sum' | 'min' | 'max' | 'count';
  step_seconds?: number;
  limit?: number;
}

export interface LogsQueryRequest {
  time_range: TimeRange;
  services?: string[];
  severity?: string[];
  search_query?: string;
  trace_id?: string;
  aggregate_by?: 'severity';
  limit?: number;
}

export interface CustomQueryRequest {
  sql: string;
  time_range: TimeRange;
  limit?: number;
}

const RELATIVE_TIME_SNAP_MS = 10_000; // Align relative preset windows to 10s buckets for backend ResultCache hits

/**
 * Converts frontend TimeRangeFilter preset or custom interval into mandatory TimeRange nanoseconds.
 */
export function timeFilterToTimeRange(timeFilter?: TimeRangeFilter): TimeRange {
  if (timeFilter?.preset === 'custom' && timeFilter.customStart && timeFilter.customEnd) {
    const startMs = new Date(timeFilter.customStart).getTime();
    const endMs = new Date(timeFilter.customEnd).getTime();
    if (Number.isFinite(startMs) && Number.isFinite(endMs) && startMs < endMs) {
      return {
        start_time_unix_nano: startMs * 1_000_000,
        end_time_unix_nano: endMs * 1_000_000,
      };
    }
  }

  // Ceil to the next 10s boundary so latest ingested records are included while concurrent/repeat queries share cache keys.
  const nowMs = Math.ceil(Date.now() / RELATIVE_TIME_SNAP_MS) * RELATIVE_TIME_SNAP_MS;

  if (!timeFilter) {
    return {
      start_time_unix_nano: (nowMs - 3600 * 1000) * 1_000_000,
      end_time_unix_nano: nowMs * 1_000_000,
    };
  }

  if (timeFilter.durationSeconds && timeFilter.durationSeconds > 0) {
    return {
      start_time_unix_nano: (nowMs - timeFilter.durationSeconds * 1000) * 1_000_000,
      end_time_unix_nano: nowMs * 1_000_000,
    };
  }

  const durationMap: Record<string, number> = {
    '15m': 15 * 60,
    '1h': 60 * 60,
    '2h': 2 * 60 * 60,
    '6h': 6 * 60 * 60,
    '24h': 24 * 60 * 60,
    '7d': 7 * 24 * 60 * 60,
    '14d': 14 * 24 * 60 * 60,
  };

  const seconds = durationMap[timeFilter.preset] || 3600;
  return {
    start_time_unix_nano: (nowMs - seconds * 1000) * 1_000_000,
    end_time_unix_nano: nowMs * 1_000_000,
  };
}

/**
 * Executes a POST query endpoint returning Apache Arrow IPC stream table.
 */
export async function executeQuery(endpoint: string, body: any): Promise<arrow.Table> {
  const url = `${DEFAULT_BACKEND_URL}${endpoint}`;
  const resp = await fetch(url, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'Accept': 'application/vnd.apache.arrow.stream',
    },
    body: JSON.stringify(body),
  });

  if (!resp.ok) {
    let errMsg = `Query failed with status ${resp.status}`;
    try {
      const errJson = await resp.json();
      if (errJson && errJson.message) {
        errMsg = errJson.message;
      }
    } catch {
      // ignore json parse error
    }
    throw new Error(errMsg);
  }

  const buffer = await resp.arrayBuffer();
  if (buffer.byteLength === 0) {
    return new arrow.Table();
  }

  return arrow.tableFromIPC(new Uint8Array(buffer));
}

export async function runTraces(req: TracesQueryRequest): Promise<arrow.Table> {
  return executeQuery('/api/v1/traces', req);
}

export async function runMetrics(req: MetricsQueryRequest): Promise<arrow.Table> {
  return executeQuery('/api/v1/metrics', req);
}

export async function runLogs(req: LogsQueryRequest): Promise<arrow.Table> {
  return executeQuery('/api/v1/logs', req);
}

export async function runCustomQuery(req: CustomQueryRequest): Promise<arrow.Table> {
  return executeQuery('/api/v1/query', req);
}

/**
 * Utility to convert an arrow.Table to an array of standard JavaScript objects.
 */
export function tableToObjects<T = any>(table: arrow.Table): T[] {
  const rows: T[] = [];
  const fields = table.schema.fields.map((f) => f.name);
  for (let i = 0; i < table.numRows; i++) {
    const rowObj: any = {};
    for (const field of fields) {
      const val = table.getChild(field)?.get(i);
      if (typeof val === 'bigint') {
        rowObj[field] = Number(val);
      } else {
        rowObj[field] = val;
      }
    }
    rows.push(rowObj);
  }
  return rows;
}
