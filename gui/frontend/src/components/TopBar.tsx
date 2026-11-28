import type { ReactNode } from "react";
// The same file the Go binaries embed; see server.fs.allow in vite.config.ts.
import iconUrl from "../../../../assets/icon.png";

// Title on the left; what you can do to the window on the right. Settings lives here rather than in a footer bar so the window ends
// where the settings end — nothing follows you down the page.

export function TopBar({ actions }: { actions?: ReactNode }) {
  return (
    <header className="mb-4 flex items-center justify-between gap-4">
      <h1 className="flex items-center gap-2 text-lg font-semibold tracking-tight">
        {/* Decorative: the word next to it already says what this is. */}
        <img alt="" className="h-6 w-auto shrink-0" src={iconUrl} />
        groovee
      </h1>
      <div className="flex shrink-0 items-center gap-1.5">
        {actions}
      </div>
    </header>
  );
}
