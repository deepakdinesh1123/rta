import * as duckdb from '@duckdb/duckdb-wasm';

let db: duckdb.AsyncDuckDB | null = null;
let conn: duckdb.AsyncDuckDBConnection | null = null;

export interface InitPayload {
  s3Endpoint: string;
  bucket: string;
  useSSL: boolean;
}

self.onmessage = async (event: MessageEvent) => {
  const { id, type, payload } = event.data;

  try {
    switch (type) {
      case 'INIT': {
        const { s3Endpoint, bucket, useSSL } = payload as InitPayload;

        // Select and instantiate DuckDB bundle
        const JSDELIVR_BUNDLES = duckdb.getJsDelivrBundles();
        const bundle = await duckdb.selectBundle(JSDELIVR_BUNDLES);

        const worker = await duckdb.createWorker(bundle.mainWorker!);
        const logger = new duckdb.ConsoleLogger(duckdb.LogLevel.WARNING);
        db = new duckdb.AsyncDuckDB(logger, worker);
        await db.instantiate(bundle.mainModule, bundle.pthreadWorker);

        conn = await db.connect();

        // Configure HTTPFS extension for public anonymous S3 access
        const endpointClean = s3Endpoint.replace(/^https?:\/\//, '');
        await conn.query(`
          INSTALL httpfs; LOAD httpfs;
          SET s3_endpoint = '${endpointClean}';
          SET s3_use_ssl = ${useSSL};
          SET s3_url_style = 'path';
          SET s3_region = 'us-east-1';
        `);

        self.postMessage({ id, type: 'INIT_OK' });
        break;
      }

      case 'CONFIG': {
        if (!conn) {
          throw new Error('DuckDB not initialized');
        }
        const { s3Endpoint, useSSL } = payload as InitPayload;
        const endpointClean = s3Endpoint.replace(/^https?:\/\//, '');
        await conn.query(`
          SET s3_endpoint = '${endpointClean}';
          SET s3_use_ssl = ${useSSL};
          SET s3_url_style = 'path';
          SET s3_region = 'us-east-1';
        `);
        self.postMessage({ id, type: 'CONFIG_OK' });
        break;
      }

      case 'QUERY': {
        if (!conn) {
          throw new Error('DuckDB connection not initialized');
        }

        const { sql } = payload as { sql: string };
        const startTime = performance.now();
        const arrowResult = await conn.query(sql);
        const executionMs = Math.round(performance.now() - startTime);

        // Convert Arrow table to standard JS rows for UI display
        const rows = arrowResult.toArray().map((row) => {
          const obj: Record<string, any> = {};
          for (const [key, val] of Object.entries(row.toJSON())) {
            if (typeof val === 'bigint') {
              obj[key] = Number.isSafeInteger(Number(val)) ? Number(val) : val.toString();
            } else if (
              (ArrayBuffer.isView(val) && val.byteLength === 16) ||
              (Array.isArray(val) && val.length === 4 && typeof val[0] === 'number')
            ) {
              // Convert 128-bit integers (HUGEINT in DuckDB) via DataView
              const view = ArrayBuffer.isView(val)
                ? new DataView(val.buffer, val.byteOffset, 16)
                : new DataView(new Uint32Array(val).buffer);
              const big = (view.getBigInt64(8, true) << 64n) | view.getBigUint64(0, true);
              const num = Number(big);
              obj[key] = Number.isSafeInteger(num) ? num : big.toString();
            } else {
              obj[key] = val;
            }
          }
          return obj;
        });

        const columns = arrowResult.schema.fields.map((f) => ({
          name: f.name,
          type: f.type.toString(),
        }));

        self.postMessage({
          id,
          type: 'QUERY_SUCCESS',
          payload: {
            rows,
            columns,
            rowCount: arrowResult.numRows,
            executionMs,
          },
        });
        break;
      }

      default:
        throw new Error(`Unknown message type: ${type}`);
    }
  } catch (err: any) {
    self.postMessage({
      id,
      type: 'QUERY_ERROR',
      error: err?.message || String(err),
    });
  }
};

