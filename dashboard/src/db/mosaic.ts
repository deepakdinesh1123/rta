import { runCustomQuery, tableToObjects, timeFilterToTimeRange, TimeRangeFilter } from './queryClient';

export interface QueryResult<T = any> {
  rows: T[];
  columns: { name: string; type: string }[];
  rowCount: number;
  executionMs: number;
}

/**
 * ServerQueryClient executes custom SQL queries on the backend native DuckDB engine.
 */
class ServerQueryClient {
  async query<T = any>(sql: string, timeFilter?: TimeRangeFilter): Promise<QueryResult<T>> {
    const t0 = performance.now();
    const timeRange = timeFilterToTimeRange(timeFilter);

    const table = await runCustomQuery({
      sql,
      time_range: timeRange,
    });

    const executionMs = Math.round(performance.now() - t0);
    const rows = tableToObjects<T>(table);
    const columns = table.schema.fields.map((f) => ({
      name: f.name,
      type: f.type.toString(),
    }));

    return {
      rows,
      columns,
      rowCount: rows.length,
      executionMs,
    };
  }
}

export const dbClient = new ServerQueryClient();
