// Plain, immutable mirror of the Go config (internal/config).
//
// The Wails-generated classes in wailsjs/go/models are the wire format; the UI
// edits these plain objects instead, so React state stays spreadable
// ({...cfg.video, fps}) and every optional field the Go side may omit is filled
// in once, at the api.ts boundary, rather than guarded at every use site.

export type Mode = "off" | "video" | "audio";
export type Edge = "left" | "right";
export type OnLock = "off" | "keepAudio" | "ignore";
export type OnExit = "off" | "ignore";

export interface DeviceConfig {
  ip: string;
  model: string;
}

export interface BarMapping {
  edge: Edge;
  flip: boolean;
}

export interface VideoConfig {
  fps: number;
  edgeFrac: number;
  smoothing: number;
  fadeOut: number;
  saturation: number;
  gammaCorrect: boolean;
  mapping: BarMapping[];
  /** Daemon-owned; carried through untouched (the Go side rewrites it on save). */
  restoreToken?: string;
}

/** A theme is either a named preset or an explicit gradient, never both. */
export interface Theme {
  preset?: string;
  gradient?: string[];
}

export interface BassBounce {
  attack: number;
  release: number;
  bassCutoffHz: number;
  gain: number;
  contrast: number;
  theme: Theme;
}

export interface AudioConfig {
  fps: number;
  source: string;
  effect: string;
  bassBounce: BassBounce;
}

export interface SessionConfig {
  onLock: OnLock;
  onExit: OnExit;
}

export interface BarConfig {
  start: number;
  count: number;
}

export interface LayoutConfig {
  segments: number;
  bars: BarConfig[];
}

export interface AppConfig {
  device: DeviceConfig;
  mode: Mode;
  video: VideoConfig;
  audio: AudioConfig;
  session: SessionConfig;
  /** Absent means "derive the geometry from the model". */
  layout?: LayoutConfig;
}

/** Pre-filled values for the geometry override, matching a two-bar H6046 set. */
export const DEFAULT_LAYOUT: LayoutConfig = {
  segments: 20,
  bars: [
    { start: 0, count: 10 },
    { start: 10, count: 10 },
  ],
};

export const DEFAULT_GRADIENT = ["#00ff00", "#ff0000"];
