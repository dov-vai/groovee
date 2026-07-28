import { useEffect, useState } from "react";
import { CheckIcon, FloppyDiskIcon } from "@phosphor-icons/react";
import { Button, Spinner, Tooltip } from "@heroui/react";

// Save reports on itself: the icon becomes a spinner while the write is in
// flight and a check once it lands, then goes back to being a save button. That
// confirmation used to be a line of text in a footer bar — the button is where
// people are already looking.

/** How long the check stays up before the button returns to its resting state. */
const CONFIRM_MS = 1600;

export function SaveButton({ onSave }: { onSave: () => Promise<boolean> }) {
  const [state, setState] = useState<"idle" | "saving" | "saved">("idle");

  useEffect(() => {
    if (state !== "saved") return;
    const t = setTimeout(() => setState("idle"), CONFIRM_MS);
    return () => clearTimeout(t);
  }, [state]);

  const save = async () => {
    setState("saving");
    // A failure drops straight back to idle — the reason belongs in the alert at
    // the top of the window, not hidden behind an icon.
    setState((await onSave()) ? "saved" : "idle");
  };

  // Ctrl+S, because an icon-only button is easy to look past.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") {
        e.preventDefault();
        void save();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  return (
    <Tooltip>
      <Tooltip.Trigger>
        <Button
          isIconOnly
          aria-label={state === "saved" ? "Saved" : "Save"}
          className={state === "saved" ? "text-success" : undefined}
          isDisabled={state === "saving"}
          variant="ghost"
          onPress={() => void save()}
        >
          {state === "saving" ? (
            <Spinner color="current" size="sm" />
          ) : state === "saved" ? (
            <CheckIcon weight="bold" />
          ) : (
            <FloppyDiskIcon />
          )}
        </Button>
      </Tooltip.Trigger>
      <Tooltip.Content showArrow>
        <Tooltip.Arrow />
        {state === "saved" ? "Saved" : "Save — Ctrl + S"}
      </Tooltip.Content>
    </Tooltip>
  );
}
