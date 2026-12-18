import { useCallback, useEffect, useRef, useState } from 'react';
import { streamSocketUrl } from '../lib/api';
import type { StreamStatus } from '../lib/types';
import { initialPlayerState, type PlayerState } from './phase';

const STALL_AFTER_MS = 5000;
const MAX_SOCKET_BACKOFF_MS = 10_000;
const CLOSE_STREAM_REMOVED = 4404;

interface Options {
  /** When false the server stops sending frames (paused, off-screen or hidden tab). */
  wantFrames: boolean;
}

/**
 * Connects to a stream's WebSocket and paints incoming JPEG frames onto a
 * canvas. Decoding uses createImageBitmap (off the main thread) and only the
 * newest frame is ever decoded, so a slow device skips frames instead of
 * falling behind.
 */
export function useStreamPlayer(id: string, { wantFrames }: Options) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const socketRef = useRef<WebSocket | null>(null);
  const wantFramesRef = useRef(wantFrames);
  const [state, setState] = useState<PlayerState>(initialPlayerState);
  const [nonce, setNonce] = useState(0);

  const patch = useCallback((p: Partial<PlayerState>) => {
    setState((prev) => {
      for (const k of Object.keys(p) as (keyof PlayerState)[]) {
        if (prev[k] !== p[k]) return { ...prev, ...p };
      }
      return prev;
    });
  }, []);

  useEffect(() => {
    let disposed = false;
    let retryTimer: ReturnType<typeof setTimeout> | undefined;
    let socketAttempts = 0;
    let decoding = false;
    let pending: ArrayBuffer | null = null;
    let framesThisSecond = 0;
    let lastFrameAt = 0;
    let serverState: StreamStatus['state'] | undefined;
    let hasFrame = false;

    const draw = (bitmap: ImageBitmap) => {
      const canvas = canvasRef.current;
      if (!canvas) return;
      if (canvas.width !== bitmap.width || canvas.height !== bitmap.height) {
        canvas.width = bitmap.width;
        canvas.height = bitmap.height;
      }
      canvas.getContext('2d')?.drawImage(bitmap, 0, 0);
      if (!hasFrame) {
        hasFrame = true;
        patch({ hasFrame: true });
      }
    };

    const decodeNext = async () => {
      if (decoding || !pending) return;
      const buf = pending;
      pending = null;
      decoding = true;
      try {
        const bitmap = await createImageBitmap(new Blob([buf], { type: 'image/jpeg' }));
        if (!disposed) draw(bitmap);
        bitmap.close();
      } catch {
        /* corrupt frame: skip it */
      } finally {
        decoding = false;
        if (pending && !disposed) void decodeNext();
      }
    };

    const connect = () => {
      const ws = new WebSocket(streamSocketUrl(id, !wantFramesRef.current));
      ws.binaryType = 'arraybuffer';
      socketRef.current = ws;
      patch({ socket: 'connecting' });

      ws.onopen = () => {
        socketAttempts = 0;
        patch({ socket: 'open' });
      };
      ws.onmessage = (ev: MessageEvent<ArrayBuffer | string>) => {
        if (typeof ev.data === 'string') {
          try {
            const msg = JSON.parse(ev.data) as { type: string; status: StreamStatus };
            if (msg.type === 'status') {
              serverState = msg.status.state;
              setState((prev) => ({ ...prev, server: msg.status }));
            }
          } catch {
            /* ignore malformed control messages */
          }
          return;
        }
        framesThisSecond++;
        lastFrameAt = performance.now();
        pending = ev.data;
        void decodeNext();
      };
      ws.onclose = (ev) => {
        if (socketRef.current === ws) socketRef.current = null;
        if (disposed) return;
        if (ev.code === CLOSE_STREAM_REMOVED) {
          patch({ socket: 'closed', removed: true });
          return;
        }
        patch({ socket: 'closed' });
        socketAttempts++;
        const delay = Math.min(500 * 2 ** (socketAttempts - 1), MAX_SOCKET_BACKOFF_MS);
        retryTimer = setTimeout(connect, delay);
      };
    };

    connect();

    // Once a second: client-side frame rate and stall detection.
    const ticker = setInterval(() => {
      const stalled =
        wantFramesRef.current &&
        serverState === 'live' &&
        lastFrameAt > 0 &&
        performance.now() - lastFrameAt > STALL_AFTER_MS;
      patch({ clientFps: framesThisSecond, stalled });
      framesThisSecond = 0;
    }, 1000);

    return () => {
      disposed = true;
      clearTimeout(retryTimer);
      clearInterval(ticker);
      const ws = socketRef.current;
      socketRef.current = null;
      if (ws) {
        ws.onclose = null;
        ws.close(1000);
      }
    };
  }, [id, nonce, patch]);

  // Tell the server to pause/resume frame delivery without reconnecting.
  useEffect(() => {
    wantFramesRef.current = wantFrames;
    const ws = socketRef.current;
    if (ws?.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify({ type: wantFrames ? 'resume' : 'pause' }));
    }
  }, [wantFrames]);

  /** Skip the server's backoff and try the source again right away. */
  const retry = useCallback(() => {
    const ws = socketRef.current;
    if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ type: 'retry' }));
    else setNonce((n) => n + 1);
  }, []);

  /** Saves the current frame as a PNG. Returns false if nothing is on screen yet. */
  const snapshot = useCallback((fileName: string) => {
    const canvas = canvasRef.current;
    if (!canvas || !canvas.width) return false;
    canvas.toBlob((blob) => {
      if (!blob) return;
      const a = document.createElement('a');
      a.href = URL.createObjectURL(blob);
      a.download = fileName;
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 1000);
    }, 'image/png');
    return true;
  }, []);

  return { canvasRef, state, retry, snapshot };
}
