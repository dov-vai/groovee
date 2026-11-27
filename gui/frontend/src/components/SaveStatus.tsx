import { useEffect, useState } from "react";
import { CheckIcon } from "@phosphor-icons/react";
import type { SaveStatus as Status } from "../hooks/useAutoSave";
import { cx } from "./ui";

// Changes save themselves (see hooks/useAutoSave), so all that's left to show is
// a quiet confirmation: "Saved" appears as a write lands and fades soon after.
// It keeps its space while hidden so the header doesn't shift as it comes and
// goes.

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
    <span className="px-1 text-xs text-muted" title="Changes save automatically">
      {/* Faded rather than removed, so it can fade; screen readers get the
          announcement from the live region instead. */}
      <span
        aria-hidden
        className={cx(
          "flex items-center gap-1 transition-opacity duration-500",
          shown ? "opacity-100" : "opacity-0",
        )}
      >
        <CheckIcon weight="bold" />
        Saved
      </span>
      <span className="sr-only" role="status">
        {shown ? "Saved" : ""}
      </span>
    </span>
  );
}
