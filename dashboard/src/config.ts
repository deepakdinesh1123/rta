/**
 * Centralized Application Configuration
 *
 * Configurable via Vite environment variables:
 * - VITE_BACKEND_URL: Base URL for the Go backend service (default: http://127.0.0.1:8080)
 * - VITE_S3_BUCKET: Telemetry S3 bucket name (default: rta-telemetry)
 */

const env = (import.meta as any).env || {};

export const DEFAULT_BACKEND_URL: string =
  env.VITE_BACKEND_URL ||
  (typeof window !== 'undefined' && window.location.hostname
    ? `${window.location.protocol}//${window.location.hostname}:8080`
    : 'http://127.0.0.1:8080');

export const DEFAULT_BUCKET: string =
  env.VITE_S3_BUCKET || 'rta-telemetry';

