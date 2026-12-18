import { useCallback, useEffect, useRef, useState } from 'react';
import { api } from '../lib/api';
import type { StreamItem } from '../lib/types';

const REFRESH_MS = 15_000;
export const UNDO_WINDOW_MS = 6000;

/**
 * The list of streams, kept in sync with the server. Deletes are deferred
 * for a few seconds so they can be undone; the server URL may contain
 * credentials we never receive, so "undo" must not mean "re-create".
 */
export function useStreams() {
  const [streams, setStreams] = useState<StreamItem[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const pendingDeletes = useRef(new Map<string, ReturnType<typeof setTimeout>>());

  const refresh = useCallback(async () => {
    try {
      const list = await api.listStreams();
      setStreams(list.filter((s) => !pendingDeletes.current.has(s.id)));
      setLoadError(null);
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : 'Failed to load streams');
    } finally {
      setLoaded(true);
    }
  }, []);

  useEffect(() => {
    void refresh();
    const timer = setInterval(() => void refresh(), REFRESH_MS);
    const onFocus = () => void refresh();
    window.addEventListener('focus', onFocus);
    return () => {
      clearInterval(timer);
      window.removeEventListener('focus', onFocus);
    };
  }, [refresh]);

  // Commit pending deletes if the page is closed during the undo window.
  useEffect(() => {
    const flush = () => {
      for (const [id, timer] of pendingDeletes.current) {
        clearTimeout(timer);
        void api.deleteStream(id).catch(() => {});
      }
      pendingDeletes.current.clear();
    };
    window.addEventListener('pagehide', flush);
    return () => window.removeEventListener('pagehide', flush);
  }, []);

  const add = useCallback(async (name: string, url: string) => {
    const created = await api.createStream(name, url);
    setStreams((prev) => [...prev.filter((s) => s.id !== created.id), created]);
    return created;
  }, []);

  const rename = useCallback(async (id: string, name: string) => {
    let previous: string | undefined;
    setStreams((prev) =>
      prev.map((s) => {
        if (s.id !== id) return s;
        previous = s.name;
        return { ...s, name };
      }),
    );
    try {
      const updated = await api.renameStream(id, name);
      setStreams((prev) => prev.map((s) => (s.id === id ? { ...s, name: updated.name } : s)));
    } catch (err) {
      setStreams((prev) => prev.map((s) => (s.id === id && previous ? { ...s, name: previous } : s)));
      throw err;
    }
  }, []);

  /** Hides the stream now and deletes it after the undo window. Returns an undo function. */
  const remove = useCallback(
    (stream: StreamItem, onFailed: (msg: string) => void) => {
      let index = -1;
      setStreams((prev) => {
        index = prev.findIndex((s) => s.id === stream.id);
        return prev.filter((s) => s.id !== stream.id);
      });
      const timer = setTimeout(() => {
        pendingDeletes.current.delete(stream.id);
        api.deleteStream(stream.id).catch((err: Error) => {
          onFailed(err.message);
          void refresh();
        });
      }, UNDO_WINDOW_MS);
      pendingDeletes.current.set(stream.id, timer);

      return () => {
        const t = pendingDeletes.current.get(stream.id);
        if (!t) return;
        clearTimeout(t);
        pendingDeletes.current.delete(stream.id);
        setStreams((prev) => {
          if (prev.some((s) => s.id === stream.id)) return prev;
          const next = [...prev];
          next.splice(index < 0 ? next.length : Math.min(index, next.length), 0, stream);
          return next;
        });
      };
    },
    [refresh],
  );

  const reorder = useCallback(async (ids: string[]) => {
    setStreams((prev) => {
      const byId = new Map(prev.map((s) => [s.id, s]));
      return ids.map((id) => byId.get(id)).filter((s): s is StreamItem => Boolean(s));
    });
    try {
      await api.reorderStreams(ids);
    } catch {
      void refresh();
    }
  }, [refresh]);

  return { streams, loaded, loadError, refresh, add, rename, remove, reorder };
}
