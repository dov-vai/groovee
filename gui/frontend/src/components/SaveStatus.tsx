import { useEffect, useState } from "react";
import { CheckIcon } from "@phosphor-icons/react";
import type { SaveStatus as Status } from "../hooks/useAutoSave";
import { cx } from "./ui";

// Changes save themselves (see hooks/useAutoSave), so all that's left to show is
// a quiet confirmation: a small "Saved" notice in the bottom-right corner that
// fades in as a write lands and out soon after. It floats over the page rather
// than holding a spot in the header, so nothing is left behind while it's
// hidden, and it never takes the pointer.

/** How long "Saved" stays up after a write lands. */
const SHOW_MS = 1600;

export function SaveStatus({ status, onSaveNow }: { status: Status; onSaveNow: () => void }) {
  const [shown, setShown] = useState(false);

  useEffect(() => {
    if (status !== "saved") return;
    setShown(true);
    const t = setTimeout(() => setShown(false), SHOW_MS);
    return () => clearTimeout(t);
  }, [status]);

  // Ctrl+S still works for anyone with the habit: it writes now rather than
  // after the pause.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") {
        e.preventDefault();
        onSaveNow();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onSaveNow]);

  return (
    <>
      {/* Faded rather than removed, so it can fade; screen readers get the
          announcement from the live region instead. */}
      <div
        aria-hidden
        className={cx(
          "pointer-events-none fixed right-4 bottom-4 z-50 flex items-center gap-1.5 rounded-full border border-border bg-surface px-3 py-1.5 text-xs text-muted shadow-lg transition-opacity duration-500",
          shown ? "opacity-100" : "opacity-0",
        )}
      >
        <CheckIcon className="text-success" weight="bold" />
        Saved
      </div>
      <span className="sr-only" role="status">
        {shown ? "Saved" : ""}
      </span>
    </>
  );
}
