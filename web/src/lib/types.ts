export type StreamState = 'idle' | 'connecting' | 'live' | 'reconnecting' | 'error';

/** Live status pushed by the backend over the stream WebSocket. */
export interface StreamStatus {
  state: StreamState;
  message?: string;
  attempt?: number;
  retryAt?: string;
  viewers: number;
  fps: number;
  kbps: number;
  width?: number;
  height?: number;
  codec?: string;
  liveSince?: string;
  updatedAt: string;
}

export interface StreamItem {
  id: string;
  name: string;
  /** Display URL; any password is redacted by the server. */
  url: string;
  createdAt: string;
  status: StreamStatus;
}

export interface DemoStream {
  name: string;
  url: string;
}

export interface AppConfig {
  maxStreams: number;
  fps: number;
  maxHeight: number;
  demoStreams: DemoStream[];
}

export interface Health {
  status: 'ok';
  version: string;
  uptimeSec: number;
  streams: number;
  live: number;
  viewers: number;
  ffmpeg: boolean;
}

export interface ProbeResult {
  codec: string;
  width: number;
  height: number;
  fps: number;
  latencyMs: number;
}

export type Layout = 'auto' | '1' | '2' | '3' | '4';
export type Theme = 'dark' | 'light';
