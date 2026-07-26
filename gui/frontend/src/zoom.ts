import { $ } from "./dom";

// Persistent UI zoom. WebKitGTK under KDE fractional scaling often reports
// devicePixelRatio 1, so there's no reliable auto-scale — offer an explicit,
// remembered zoom instead (buttons + Ctrl +/-/0).
const KEY = "govee-zoom";
let zoom = parseFloat(localStorage.getItem(KEY) ?? "") || 1;

function apply(): void {
  document.documentElement.style.setProperty("zoom", String(zoom));
  $("z-val").textContent = `${Math.round(zoom * 100)}%`;
  localStorage.setItem(KEY, String(zoom));
}

function set(z: number): void {
  zoom = Math.min(2.5, Math.max(0.6, Math.round(z * 20) / 20));
  apply();
}

export function initZoom(): void {
  $("z-in").onclick = () => set(zoom + 0.1);
  $("z-out").onclick = () => set(zoom - 0.1);
  window.addEventListener("keydown", (e) => {
    if (!(e.ctrlKey || e.metaKey)) return;
    if (e.key === "=" || e.key === "+") {
      e.preventDefault();
      set(zoom + 0.1);
    } else if (e.key === "-") {
      e.preventDefault();
      set(zoom - 0.1);
    } else if (e.key === "0") {
      e.preventDefault();
      set(1);
    }
  });
  apply();
}
