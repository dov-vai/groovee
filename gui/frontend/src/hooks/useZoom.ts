import { useCallback, useEffect, useState } from "react";

// Persistent UI zoom. WebKitGTK under KDE fractional scaling often reports
// devicePixelRatio 1, so there's no reliable auto-scale — offer an explicit,
// remembered zoom instead (buttons + Ctrl +/-/0).
const KEY = "govee-zoom";
const STEP = 0.1;

const clamp = (z: number) => Math.min(2.5, Math.max(0.6, Math.round(z * 20) / 20));

export interface Zoom {
  zoom: number;
  zoomIn: () => void;
  zoomOut: () => void;
}

export function useZoom(): Zoom {
  const [zoom, setZoom] = useState(() => parseFloat(localStorage.getItem(KEY) ?? "") || 1);

  const adjust = useCallback((delta: number) => setZoom((z) => clamp(z + delta)), []);

  useEffect(() => {
    document.documentElement.style.setProperty("zoom", String(zoom));
    localStorage.setItem(KEY, String(zoom));
  }, [zoom]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!(e.ctrlKey || e.metaKey)) return;
      if (e.key === "=" || e.key === "+") adjust(STEP);
      else if (e.key === "-") adjust(-STEP);
      else if (e.key === "0") setZoom(1);
      else return;
      e.preventDefault();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [adjust]);

  return { zoom, zoomIn: () => adjust(STEP), zoomOut: () => adjust(-STEP) };
}
