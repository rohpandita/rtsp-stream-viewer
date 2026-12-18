import { useCallback, useEffect, useState } from 'react';
import { api } from '../lib/api';
import type { AppConfig, Health } from '../lib/types';

export type BackendState = 'checking' | 'online' | 'offline';

/** Polls the health endpoint and loads the server config once it is reachable. */
export function useBackend() {
  const [state, setState] = useState<BackendState>('checking');
  const [health, setHealth] = useState<Health | null>(null);
  const [config, setConfig] = useState<AppConfig | null>(null);

  const check = useCallback(async () => {
    const ctrl = new AbortController();
    const timeout = setTimeout(() => ctrl.abort(), 4000);
    try {
      const h = await api.health(ctrl.signal);
      setHealth(h);
      setState('online');
    } catch {
      setState('offline');
    } finally {
      clearTimeout(timeout);
    }
  }, []);

  useEffect(() => {
    void check();
    const timer = setInterval(() => void check(), 5000);
    return () => clearInterval(timer);
  }, [check]);

  useEffect(() => {
    if (state !== 'online' || config) return;
    api.config().then(setConfig).catch(() => {});
  }, [state, config]);

  return { state, health, config, recheck: check };
}
