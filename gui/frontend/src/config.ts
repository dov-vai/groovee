// Plain, immutable mirror of the Go config (internal/config).
//
// The Wails-generated classes in wailsjs/go/models are the wire format; the UI
// edits these plain objects instead, so React state stays spreadable
// ({...cfg.video, fps}) and every optional field the Go side may omit is filled
// in once, at the api.ts boundary, rather than guarded at every use site.

/** Effects the device plays by itself, picked on the Device tab. */
export type DeviceMode = "scene" | "music" | "color" | "diy";
export type Mode = "off" | "video" | "audio" | DeviceMode;

export const isDeviceMode = (m: Mode): m is DeviceMode =>
  m === "scene" || m === "music" || m === "color" || m === "diy";
export type OnLock = "off" | "keepAudio" | "ignore";
export type OnExit = "off" | "ignore";

export type Side = "left" | "above" | "below" | "right";

/** Where one piece of the device sits around the screen (internal/config). */
export interface Placement {
  side: Side;
  lying: boolean;
  /** Upside down when standing, left-right swapped when lying. */
  reversed: boolean;
  /** Switched off on its own (pieces with canSwitch). */
  off?: boolean;
}

/** What picking or typing a device decides; the placement follows from it. */
export type DeviceAddress = Pick<DeviceSettings, "ip" | "model">;

/** One piece of the device, as the GUI backend describes it (gui/pieces.go). */
export interface PieceInfo {
  name: string;
  canLie: boolean;
  /** Default side. */
  side: Side;
  /** Horizontal slice of the device picture showing this piece; [0, 0] = none. */
  crop: [number, number];
  /** Can be switched on and off on its own. */
  canSwitch: boolean;
  /** Its segments as static colors number them, bottom to top. */
  colorSegments: number[];
}

const isHorizontal = (side: Side) => side === "above" || side === "below";

/** The default placement a piece takes on a side: lying flat above or below
 *  the screen when it can, standing otherwise. */
export const placeOn = (piece: PieceInfo, side: Side): Placement => ({
  side,
  lying: piece.canLie && isHorizontal(side),
  reversed: false,
});

/** Every piece's placement, saved or default: the same rules as Resolve in
 *  internal/app/placement.go. */
export function resolvePlacements(pieces: PieceInfo[], saved: Placement[]): Placement[] {
  return pieces.map((piece, i) => {
    const p = saved[i] ?? placeOn(piece, piece.side);
    return piece.canLie ? p : { ...p, lying: false, reversed: false };
  });
}

export interface VideoConfig {
  fps: number;
  edgeFrac: number;
  smoothing: number;
  fadeOut: number;
  saturation: number;
  gammaCorrect: boolean;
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

/** What every device shares: the screen capture and the audio it listens to. */
export interface CaptureConfig {
  /** Daemon-owned; carried through untouched (the Go side rewrites it on save). */
  restoreToken?: string;
  /** "" = the default output. */
  audioSource: string;
}

/** The whole config file: the setup's devices, and what they share. */
export interface AppConfig {
  devices: DeviceSettings[];
  session: SessionConfig;
  capture: CaptureConfig;
}

/** One device of the setup: where it is, where its pieces sit, and what plays
 *  on it (internal/config DeviceConfig). */
export interface DeviceSettings {
  ip: string;
  model: string;
  /** Shown instead of the model's name when set. */
  name?: string;
  /** One per piece, in piece order; missing entries use the piece's default. */
  placement: Placement[];
  mode: Mode;
  /** The device effect last picked, which the tray's Device item plays. */
  deviceMode?: DeviceMode;
  video: VideoConfig;
  audio: AudioConfig;
  /** Absent means "derive the geometry from the model". */
  layout?: LayoutConfig;
  /** The built-in scene "scene" mode plays; absent until one is picked. */
  scene?: SceneConfig;
  music: MusicConfig;
  color: ColorConfig;
  diy: DIYConfig;
}

/** A DIY effect: 1 style, or 2-4 played in turn (internal/config DIY). */
export interface DIYConfig {
  effects: string[];
  colors: string[];
  /** 0-100 */
  speed: number;
}

/** A static color: one entry for the whole device, or one per segment. */
export interface ColorConfig {
  segments: SegmentColor[];
}

export interface SegmentColor {
  color: string;
  /** > 0: a white temperature (2000-9000 K) instead of color. */
  kelvin: number;
  /** 1-100 */
  brightness: number;
}

/** The device's own music mode (internal/config Music). */
export interface MusicConfig {
  preset: string;
  /** 0-99 */
  sensitivity: number;
  /** Presets with a style: soft rather than dynamic. */
  soft: boolean;
  /** Each piece gets a fixed color (pieceColors, piece order) instead of the
   *  device picking colors. Presets without a color list. */
  fixedColor: boolean;
  pieceColors: string[];
  /** 1-8 colors the color-list presets cycle. */
  colors: string[];
}

/** The config sections of the device effects you edit (rather than pick). */
export type EffectKey = "music" | "color" | "diy";
export type EffectChange = <K extends EffectKey>(
  key: K,
  patch: Partial<DeviceSettings[K]>,
  /** Write it now rather than after auto-save's pause (a pick, not a drag). */
  playNow?: boolean,
) => void;

/** What a model plays by itself (internal/govee Features). */
export interface Features {
  musicPresets: MusicPreset[];
  /** Segments that take a static color of their own; 0 = whole device only. */
  segmentColors: number;
  diyStyles: DIYStyle[];
  /** Whether the model plays combos of DIY styles (the lamp plays one). */
  diyCombos: boolean;
}

export interface DIYStyle {
  name: string;
  label: string;
}

export interface MusicPreset {
  name: string;
  label: string;
  colorList: boolean;
  style: boolean;
}

export const MAX_COLORS = 8;

/** A built-in scene, kept whole so the daemon can restore it offline. */
export interface SceneConfig {
  name: string;
  code: number;
  /** Base64 animation data; "" for scenes the firmware knows by code alone. */
  param: string;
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
