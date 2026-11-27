import { useCallback, useEffect, useRef, useState } from "react";

// Settings save themselves. A change is written once edits pause for
// SETTLE_MS, so dragging a slider writes the value it settles on rather than
// every step on the way — the daemon applies each write live, so the lights
// follow along without any Save. flush writes straight away: Ctrl+S, and picks
// that should take effect at once (a scene).
//
// The first value the hook sees is the one just loaded from disk, so it isn't
// written back.
//
// Writes go out one at a time, in order: each is a separate call into Go, and
// two in flight at once could land out of order, leaving the older one on disk.

const SETTLE_MS = 500;

export type SaveStatus = "idle" | "saving" | "saved";

export interface AutoSave<T> {
  status: SaveStatus;
  /** Writes value (the latest one by default) now instead of waiting. */
  flush: (value?: T) => Promise<void>;
  /** Marks value as already on disk (it came from there), so it isn't written
   *  back; drops any pending write it replaces. Call before showing it. */
  adopt: (value: T) => void;
}

/** save writes one value and reports whether it landed; it shows its own errors. */
export function useAutoSave<T>(value: T | null, save: (v: T) => Promise<boolean>): AutoSave<T> {
  const [status, setStatus] = useState<SaveStatus>("idle");
  // The value most recently written (or loaded), so a re-render with the same
  // value, or a value flush already wrote, doesn't write again.
  const written = useRef<T | null>(null);
  const latest = useRef(value);
  latest.current = value;
  const saver = useRef(save);
  saver.current = save;
  const queue = useRef(Promise.resolve());
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);

  const write = useCallback((v: T) => {
    clearTimeout(timer.current);
    written.current = v;
    setStatus("saving");
    queue.current = queue.current.then(async () => {
      // A failure goes quietly back to idle: the reason is in the alert at the
      // top of the window.
      setStatus((await saver.current(v)) ? "saved" : "idle");
    });
    return queue.current;
  }, []);

  useEffect(() => {
    if (value === null || value === written.current) return;
    if (written.current === null) {
      written.current = value; // just loaded: already on disk
      return;
    }
    clearTimeout(timer.current);
    timer.current = setTimeout(() => void write(value), SETTLE_MS);
  }, [value, write]);

  // Closing the window flushes a pending edit first (App listens for the
  // "closing" event), so this only cancels the timer on unmount.
  useEffect(() => () => clearTimeout(timer.current), []);

  const flush = useCallback(
    async (v?: T) => {
      const next = v ?? latest.current;
      if (next !== null) await write(next);
    },
    [write],
  );

  const adopt = useCallback((v: T) => {
    clearTimeout(timer.current);
    written.current = v;
  }, []);

  return { status, flush, adopt };
}
