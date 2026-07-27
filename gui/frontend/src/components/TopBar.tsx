import { MinusIcon, PlusIcon } from "@phosphor-icons/react";
import type { Zoom } from "../hooks/useZoom";

export function TopBar({ zoom, zoomIn, zoomOut }: Zoom) {
  return (
    <header className="topbar">
      <div>
        <h1>govee-sync</h1>
        <p className="sub">Sync your lights to the screen or audio.</p>
      </div>
      <div className="zoom" title="Zoom (Ctrl + / - / 0)">
        <button className="icon" aria-label="Zoom out" onClick={zoomOut}>
          <MinusIcon />
        </button>
        <span className="val">{Math.round(zoom * 100)}%</span>
        <button className="icon" aria-label="Zoom in" onClick={zoomIn}>
          <PlusIcon />
        </button>
      </div>
    </header>
  );
}
