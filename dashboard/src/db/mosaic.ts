import { DEFAULT_BACKEND_URL, DEFAULT_BUCKET } from '../config';

export interface QueryResult<T = any> {
  rows: T[];
  columns: { name: string; type: string }[];
  rowCount: number;
  executionMs: number;
}

class DuckDBClient {
  private worker: Worker | null = null;
  private pendingRequests = new Map<
    string,
    { resolve: (val: any) => void; reject: (err: any) => void }
  >();
  private initialized = false;
  private initPromise: Promise<void> | null = null;

  init(s3Endpoint = DEFAULT_BACKEND_URL, bucket = DEFAULT_BUCKET, useSSL = false): Promise<void> {
    if (this.initialized) return Promise.resolve();
    if (this.initPromise) return this.initPromise;

    this.initPromise = new Promise((resolve, reject) => {
      this.worker = new Worker(new URL('./duckdb.worker.ts', import.meta.url), {
        type: 'module',
      });

      this.worker.onmessage = (event) => {
        const { id, type, payload, error } = event.data;

        if (type === 'INIT_OK') {
          this.initialized = true;
          resolve();
          return;
        }

        const pending = this.pendingRequests.get(id);
        if (!pending) return;

        this.pendingRequests.delete(id);
        if (type === 'QUERY_SUCCESS') {
          pending.resolve(payload);
        } else {
          pending.reject(new Error(error || 'Query failed'));
        }
      };

      this.worker.onerror = (err) => {
        reject(err);
      };

      this.worker.postMessage({
        id: 'init',
        type: 'INIT',
        payload: { s3Endpoint, bucket, useSSL },
      });
    });

    return this.initPromise;
  }

  reconfigure(s3Endpoint: string, useSSL = false): Promise<void> {
    if (!this.initialized || !this.worker) {
      return this.init(s3Endpoint, 'rta-telemetry', useSSL);
    }

    const currentWorker = this.worker;
    return new Promise((resolve) => {
      const handleConfigOk = (event: MessageEvent) => {
        if (event.data?.type === 'CONFIG_OK') {
          currentWorker.removeEventListener('message', handleConfigOk);
          resolve();
        }
      };
      currentWorker.addEventListener('message', handleConfigOk);
      currentWorker.postMessage({
        id: 'config',
        type: 'CONFIG',
        payload: { s3Endpoint, useSSL },
      });
    });
  }

  async query<T = any>(sql: string): Promise<QueryResult<T>> {
    if (!this.initialized) {
      await this.init();
    }

    const id = Math.random().toString(36).substring(2, 9);
    return new Promise((resolve, reject) => {
      this.pendingRequests.set(id, { resolve, reject });
      this.worker!.postMessage({
        id,
        type: 'QUERY',
        payload: { sql },
      });
    });
  }

  isInitialized(): boolean {
    return this.initialized;
  }
}

export const dbClient = new DuckDBClient();

