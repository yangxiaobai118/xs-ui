import { useRef, useState } from 'react';

export interface PendingActionState {
  pending: string | null;
  busy: boolean;
  run: (key: string, task: () => Promise<void>) => Promise<void>;
  actionState: (key: string) => { loading: boolean; disabled: boolean };
}

/**
 * Runs one mutation at a time: the clicked control reports its own key as
 * loading while every other action control waits.
 */
export function usePendingAction(): PendingActionState {
  const [pending, setPending] = useState<string | null>(null);
  const pendingRef = useRef<string | null>(null);
  const busy = pending !== null;
  const run = async (key: string, task: () => Promise<void>) => {
    if (pendingRef.current !== null) return;
    pendingRef.current = key;
    setPending(key);
    try {
      await task();
    } finally {
      pendingRef.current = null;
      setPending(null);
    }
  };
  const actionState = (key: string) => ({
    loading: pending === key,
    disabled: busy && pending !== key,
  });
  return { pending, busy, run, actionState };
}
