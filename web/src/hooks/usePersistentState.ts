import { useCallback, useState } from 'react';

/** useState backed by localStorage. Values are stored as plain strings. */
export function usePersistentState<T extends string>(key: string, fallback: T, allowed: readonly T[]) {
  const [value, setValue] = useState<T>(() => {
    try {
      const stored = localStorage.getItem(key) as T | null;
      return stored && allowed.includes(stored) ? stored : fallback;
    } catch {
      return fallback;
    }
  });
  const update = useCallback(
    (next: T) => {
      setValue(next);
      try {
        localStorage.setItem(key, next);
      } catch {
        /* storage disabled */
      }
    },
    [key],
  );
  return [value, update] as const;
}
