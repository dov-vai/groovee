// Inline SVG icons — a tiny hand-rolled set instead of the ~4MB Phosphor
// webfont. Each entry is the inner markup of a 24×24 stroked icon; icon() wraps
// it in an <svg> that inherits color via currentColor.

const PATHS: Record<string, string> = {
  minus: `<line x1="5" y1="12" x2="19" y2="12"/>`,
  plus: `<line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/>`,
  x: `<line x1="6" y1="6" x2="18" y2="18"/><line x1="18" y1="6" x2="6" y2="18"/>`,
  check: `<polyline points="5 12 10 17 19 6"/>`,
  lightbulb: `<path d="M12 3a6 6 0 0 0-3.5 10.9c.3.2.5.6.5 1V16h6v-1.1c0-.4.2-.8.5-1A6 6 0 0 0 12 3Z"/><line x1="9" y1="19" x2="15" y2="19"/><line x1="10" y1="22" x2="14" y2="22"/>`,
  refresh: `<path d="M20 8a8 8 0 1 0 .6 6"/><polyline points="20 3 20 8 15 8"/>`,
  sun: `<circle cx="12" cy="12" r="4.2"/><line x1="12" y1="2.5" x2="12" y2="4.2"/><line x1="12" y1="19.8" x2="12" y2="21.5"/><line x1="2.5" y1="12" x2="4.2" y2="12"/><line x1="19.8" y1="12" x2="21.5" y2="12"/><line x1="5.2" y1="5.2" x2="6.4" y2="6.4"/><line x1="17.6" y1="17.6" x2="18.8" y2="18.8"/><line x1="5.2" y1="18.8" x2="6.4" y2="17.6"/><line x1="17.6" y1="6.4" x2="18.8" y2="5.2"/>`,
  sliders: `<line x1="4" y1="8" x2="20" y2="8"/><line x1="4" y1="16" x2="20" y2="16"/><circle cx="9" cy="8" r="2.4"/><circle cx="15" cy="16" r="2.4"/>`,
  power: `<line x1="12" y1="3" x2="12" y2="11"/><path d="M7 6.3a7 7 0 1 0 10 0"/>`,
  monitor: `<rect x="3" y="4" width="18" height="12" rx="1.5"/><line x1="8" y1="20" x2="16" y2="20"/><line x1="12" y1="16" x2="12" y2="20"/>`,
  waveform: `<line x1="4" y1="10" x2="4" y2="14"/><line x1="8" y1="7" x2="8" y2="17"/><line x1="12" y1="4" x2="12" y2="20"/><line x1="16" y1="8" x2="16" y2="16"/><line x1="20" y1="10" x2="20" y2="14"/>`,
  droplet: `<path d="M12 3.5s6 6 6 10.5a6 6 0 0 1-12 0C6 9.5 12 3.5 12 3.5Z"/>`,
  disc: `<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="2.3"/>`,
  spinner: `<path d="M12 3a9 9 0 1 0 9 9"/>`,
};

/** icon returns the <svg> markup for a named icon (empty <svg> if unknown). */
export function icon(name: string): string {
  return `<svg class="ico ico-${name}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">${PATHS[name] ?? ""}</svg>`;
}

/** hydrateIcons replaces every <i data-icon="name"> placeholder in the static
 *  HTML with its inline SVG element (the <i> wrapper is dropped so the SVG sits
 *  directly in its flex container and centers cleanly). */
export function hydrateIcons(root: ParentNode = document): void {
  root.querySelectorAll<HTMLElement>("[data-icon]").forEach((e) => {
    const t = document.createElement("template");
    t.innerHTML = icon(e.dataset.icon || "");
    const svg = t.content.firstElementChild;
    if (svg) e.replaceWith(svg);
  });
}
