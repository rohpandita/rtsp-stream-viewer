import { useSyncExternalStore } from 'react';
import type { Phase } from './phase';

/**
 * A tiny shared store so components outside a tile (the sidebar, the toolbar
 * counters) can show each player's phase without prop drilling.
 */
const phases = new Map<string, Phase>();
const listeners = new Set<() => void>();
let version = 0;

function emit() {
  version++;
  listeners.forEach((l) => l());
}

export function setPhase(id: string, phase: Phase) {
  if (phases.get(id) === phase) return;
  phases.set(id, phase);
  emit();
}

export function clearPhase(id: string) {
  if (phases.delete(id)) emit();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function usePhase(id: string): Phase | undefined {
  return useSyncExternalStore(subscribe, () => phases.get(id));
}

/** Re-renders whenever any phase changes; returns a counting helper. */
export function usePhaseCounts(ids: string[]): Record<Phase, number> {
  useSyncExternalStore(subscribe, () => version);
  const counts: Record<Phase, number> = {
    connecting: 0,
    live: 0,
    stalled: 0,
    reconnecting: 0,
    error: 0,
    offline: 0,
    paused: 0,
  };
  for (const id of ids) {
    const p = phases.get(id);
    if (p) counts[p]++;
  }
  return counts;
}
