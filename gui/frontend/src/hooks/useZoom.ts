import { useCallback, useEffect, useState } from "react";

// Persistent UI scale. WebKitGTK under KDE fractional scaling often reports
// devicePixelRatio 1, so there's no reliable auto-scale — offer an explicit,
// remembered one instead: steppers in Settings, plus Ctrl +/-/0 for the people
// who never open Settings.
//
// It scales the root font size rather than using CSS `zoom`. Everything here
// sizes in rem (Tailwind's spacing scale, HeroUI's radii, this app's own
// columns), so the result is the same — except that `zoom` quietly breaks every
// popover and modal: they're positioned from getBoundingClientRect(), which
// reports zoomed coordinates, but collision-tested against window.innerWidth,
// which is not zoomed. Menus then open past the edge of the window.
const KEY = "govee-zoom";
const STEP = 0.1;

const clamp = (z: number) => Math.min(2.5, Math.max(0.6, Math.round(z * 20) / 20));

export interface Zoom {
  zoom: number;
  /** Sets the scale directly, clamped to the same range the shortcuts use. */
  setZoom: (zoom: number) => void;
}

export function useZoom(): Zoom {
  const [zoom, setZoom] = useState(() => parseFloat(localStorage.getItem(KEY) ?? "") || 1);

  const adjust = useCallback((delta: number) => setZoom((z) => clamp(z + delta)), []);

  useEffect(() => {
    document.documentElement.style.fontSize = `${zoom * 100}%`;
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

  return { zoom, setZoom: useCallback((z: number) => setZoom(clamp(z)), []) };
}
