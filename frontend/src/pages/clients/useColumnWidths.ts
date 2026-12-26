import { useCallback, useMemo, useRef, useState } from 'react';

import { SPEED_COLUMN_WIDTH } from '@/components/utility/speedTagStyle';

const COLUMN_WIDTHS_KEY = 'clientsColumnWidths';

// Upper bound prevents corrupt or extreme stored values from breaking table layout.
export const MAX_COLUMN_WIDTH = 800;

export const CLIENT_COLUMN_SIZING = {
  actions: { defaultWidth: 200, minWidth: 160 },
  enable: { defaultWidth: 80, minWidth: 64 },
  online: { defaultWidth: 90, minWidth: 72 },
  email: { defaultWidth: 220, minWidth: 156 },
  group: { defaultWidth: 130, minWidth: 72 },
  inboundIds: { defaultWidth: 170, minWidth: 110 },
  traffic: { defaultWidth: 300, minWidth: 200 },
  speed: { defaultWidth: SPEED_COLUMN_WIDTH, minWidth: 96 },
  remaining: { defaultWidth: 130, minWidth: 68 },
  expiryTime: { defaultWidth: 130, minWidth: 84 },
} as const;

export type ClientColumnKey = keyof typeof CLIENT_COLUMN_SIZING;
export type CustomColumnWidths = Partial<Record<ClientColumnKey, number>>;

function isClientColumnKey(key: string): key is ClientColumnKey {
  return Object.prototype.hasOwnProperty.call(CLIENT_COLUMN_SIZING, key);
}

function clampWidth(key: ClientColumnKey, width: number): number {
  const { minWidth } = CLIENT_COLUMN_SIZING[key];
  return Math.min(MAX_COLUMN_WIDTH, Math.max(minWidth, Math.round(width)));
}

function readCustomColumnWidths(): CustomColumnWidths {
  try {
    const raw: unknown = JSON.parse(localStorage.getItem(COLUMN_WIDTHS_KEY) || '{}');
    if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return {};
    const out: CustomColumnWidths = {};
    for (const [key, value] of Object.entries(raw)) {
      if (
        isClientColumnKey(key) &&
        typeof value === 'number' &&
        Number.isFinite(value) &&
        value > 0
      ) {
        out[key] = clampWidth(key, value);
      }
    }
    return out;
  } catch {
    return {};
  }
}

function persistCustomColumnWidths(next: CustomColumnWidths) {
  try {
    if (Object.keys(next).length === 0) {
      localStorage.removeItem(COLUMN_WIDTHS_KEY);
    } else {
      localStorage.setItem(COLUMN_WIDTHS_KEY, JSON.stringify(next));
    }
  } catch {
    // Keep in-memory widths when storage is blocked or quota-exhausted.
  }
}

export function useClientColumnWidths() {
  const [customWidths, setCustomWidths] = useState<CustomColumnWidths>(readCustomColumnWidths);
  const committedRef = useRef<CustomColumnWidths>(customWidths);

  // Live drag updates stay in React state so pointermove never hits storage.
  const previewColumnWidth = useCallback((key: ClientColumnKey, width: number) => {
    const clamped = clampWidth(key, width);
    setCustomWidths((prev) => (prev[key] === clamped ? prev : { ...prev, [key]: clamped }));
  }, []);

  const commitColumnWidth = useCallback((key: ClientColumnKey, width: number) => {
    const clamped = clampWidth(key, width);
    const next: CustomColumnWidths = { ...committedRef.current, [key]: clamped };
    committedRef.current = next;
    setCustomWidths(next);
    persistCustomColumnWidths(next);
  }, []);

  const discardColumnPreview = useCallback(() => {
    setCustomWidths(committedRef.current);
  }, []);

  const resetColumnWidth = useCallback((key: ClientColumnKey) => {
    if (!(key in committedRef.current)) {
      setCustomWidths((prev) => {
        if (!(key in prev)) return prev;
        const next = { ...prev };
        delete next[key];
        return next;
      });
      return;
    }
    const next: CustomColumnWidths = { ...committedRef.current };
    delete next[key];
    committedRef.current = next;
    setCustomWidths(next);
    persistCustomColumnWidths(next);
  }, []);

  const resetAllWidths = useCallback(() => {
    committedRef.current = {};
    setCustomWidths({});
    persistCustomColumnWidths({});
  }, []);

  const hasCustomWidths = useMemo(() => Object.keys(customWidths).length > 0, [customWidths]);

  const widthFor = useCallback(
    (key: ClientColumnKey): number | undefined => {
      if (customWidths[key] !== undefined) return customWidths[key];
      // Client remains fluid unless explicitly resized so wide viewports reflow naturally.
      if (key === 'email') return undefined;
      return CLIENT_COLUMN_SIZING[key].defaultWidth;
    },
    [customWidths],
  );

  return {
    customWidths,
    hasCustomWidths,
    widthFor,
    previewColumnWidth,
    commitColumnWidth,
    discardColumnPreview,
    resetColumnWidth,
    resetAllWidths,
  };
}
