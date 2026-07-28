import type { ReactNode } from "react";

// Title on the left; what the window is pointed at and what you can do to it on
// the right. Save and Settings live here rather than in a footer bar so the
// window ends where the settings end — nothing follows you down the page.

export function TopBar({ device, actions }: { device?: ReactNode; actions?: ReactNode }) {
  return (
    <header className="mb-4 flex items-center justify-between gap-4">
      <h1 className="text-lg font-semibold tracking-tight">govee-sync</h1>
      <div className="flex shrink-0 items-center gap-1.5">
        {device}
        {actions}
      </div>
    </header>
  );
}
