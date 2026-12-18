import type { AppConfig, Health, ProbeResult, StreamItem } from './types';

/** Backend base URL. Empty means same origin (the Vite dev proxy or a combined deploy). */
export const API_BASE = ((import.meta.env.VITE_API_URL as string | undefined) ?? '').replace(/\/+$/, '');

export class ApiError extends Error {
  readonly status: number;
  constructor(message: string, status: number) {
    super(message);
    this.status = status;
  }
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  let res: Response;
  try {
    res = await fetch(API_BASE + path, {
      ...init,
      headers: { 'Content-Type': 'application/json', ...init.headers },
    });
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') throw err;
    throw new ApiError('Cannot reach the stream server', 0);
  }
  if (!res.ok) {
    let message = res.statusText || `Request failed (${res.status})`;
    try {
      const body = (await res.json()) as { error?: string };
      if (body.error) message = body.error;
    } catch {
      /* not JSON */
    }
    throw new ApiError(message, res.status);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

const json = (body: unknown) => JSON.stringify(body);

export const api = {
  health: (signal?: AbortSignal) => request<Health>('/api/health', { signal }),
  config: () => request<AppConfig>('/api/config'),
  listStreams: () => request<{ streams: StreamItem[] }>('/api/streams').then((r) => r.streams),
  createStream: (name: string, url: string) =>
    request<StreamItem>('/api/streams', { method: 'POST', body: json({ name, url }) }),
  renameStream: (id: string, name: string) =>
    request<StreamItem>(`/api/streams/${encodeURIComponent(id)}`, { method: 'PATCH', body: json({ name }) }),
  deleteStream: (id: string) =>
    request<void>(`/api/streams/${encodeURIComponent(id)}`, { method: 'DELETE', keepalive: true }),
  reorderStreams: (ids: string[]) =>
    request<{ streams: StreamItem[] }>('/api/streams/order', { method: 'PUT', body: json({ ids }) }),
  probe: (url: string, signal?: AbortSignal) =>
    request<ProbeResult>('/api/probe', { method: 'POST', body: json({ url }), signal }),
};

/** WebSocket URL for a stream's live feed. */
export function streamSocketUrl(id: string, paused: boolean): string {
  const base = API_BASE || window.location.origin;
  const url = new URL(`${base}/api/streams/${encodeURIComponent(id)}/ws`);
  url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
  if (paused) url.searchParams.set('paused', '1');
  return url.toString();
}

/** Human readable backend location, for error banners. */
export function backendLabel(): string {
  return API_BASE || `${window.location.origin} (proxied)`;
}
