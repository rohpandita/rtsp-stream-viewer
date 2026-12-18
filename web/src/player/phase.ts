import type { StreamStatus } from '../lib/types';

export type SocketState = 'connecting' | 'open' | 'closed';

/** Everything the UI needs to know about one player. */
export interface PlayerState {
  socket: SocketState;
  server: StreamStatus | null;
  hasFrame: boolean;
  stalled: boolean;
  clientFps: number;
  removed: boolean;
}

/** The single state a tile shows, derived from socket + server + user state. */
export type Phase = 'connecting' | 'live' | 'stalled' | 'reconnecting' | 'error' | 'offline' | 'paused';

export const initialPlayerState: PlayerState = {
  socket: 'connecting',
  server: null,
  hasFrame: false,
  stalled: false,
  clientFps: 0,
  removed: false,
};

export function phaseOf(p: PlayerState, userPaused: boolean): Phase {
  if (userPaused) return 'paused';
  if (p.socket === 'closed') return 'offline';
  if (p.socket === 'connecting' || !p.server) return 'connecting';
  switch (p.server.state) {
    case 'live':
      return p.stalled ? 'stalled' : 'live';
    case 'reconnecting':
      return 'reconnecting';
    case 'error':
      return 'error';
    default:
      return 'connecting';
  }
}

export const phaseLabel: Record<Phase, string> = {
  connecting: 'Connecting',
  live: 'Live',
  stalled: 'No signal',
  reconnecting: 'Reconnecting',
  error: 'Error',
  offline: 'Offline',
  paused: 'Paused',
};
