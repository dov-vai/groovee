// The audio themes, as colour stops rather than CSS strings, so the same
// definition can paint a swatch *and* be sampled per light segment by the
// preview strip. A theme the daemon derives at runtime (album art) has no fixed
// stops; `stops: null` marks that and callers substitute a neutral wash.

export interface Preset {
  key: string;
  name: string;
  /** null when the colours are decided at play time, not configured here. */
  stops: string[] | null;
}

export const PRESETS: Preset[] = [
  // The app icon's own colours, in the order the mark sweeps through them.
  { key: "groovee", name: "Groovee", stops: ["#3ebeff", "#fc32d6", "#eeaa23"] },
  { key: "vu", name: "VU", stops: ["#22c55e", "#eab308", "#ef4444"] },
  { key: "fire", name: "Fire", stops: ["#ef4444", "#f97316", "#fde047"] },
  { key: "ocean", name: "Ocean", stops: ["#22d3ee", "#3b82f6", "#1e3a8a"] },
  {
    key: "rainbow",
    name: "Rainbow",
    stops: ["#ff0000", "#ffff00", "#00ff00", "#00ffff", "#0000ff", "#ff00ff"],
  },
  { key: "nebula", name: "Nebula", stops: ["#10b981", "#22d3ee", "#8b5cf6", "#f472b6"] },
  { key: "dusk", name: "Dusk", stops: ["#7e2268", "#ec4899", "#f97316", "#fde047"] },
  { key: "vapor", name: "Vapor", stops: ["#ec4899", "#22d3ee", "#a855f7", "#f97316"] },
  { key: "gem", name: "Gem", stops: ["#059669", "#2563eb", "#9333ea", "#e11d48"] },
  { key: "white", name: "White", stops: ["#ffffff"] },
  { key: "album", name: "Album", stops: null },
];

/** A single stop still needs two colours to make a gradient. */
export const gradientCss = (stops: string[], angle = "90deg") =>
  `linear-gradient(${angle}, ${(stops.length === 1 ? [stops[0], stops[0]] : stops).join(",")})`;

export const normalizeHex = (hex: string) => (hex.startsWith("#") ? hex : `#${hex}`);
