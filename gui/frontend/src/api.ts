// Typed facade over the Wails-generated bindings. The generated files (wailsjs/)
// mirror the Go structs, so the types stay in sync with the backend
// automatically; `wails build` regenerates them.
//
// Config crosses this boundary in both directions: incoming configs are
// normalized into the plain AppConfig the UI edits (see config.ts), outgoing
// ones are handed back to the generated class so Wails marshals them as Go
// expects.

import * as App from "../wailsjs/go/main/App";
import { EventsOn } from "../wailsjs/runtime/runtime";
import { config } from "../wailsjs/go/models";
import type { audio, govee, panels, scenes as sceneModels } from "../wailsjs/go/models";
import type {
  AppConfig,
  DeviceMode,
  DeviceSettings,
  Features,
  LayoutConfig,
  Mode,
  OnExit,
  OnLock,
  PieceInfo,
  Placement,
  Side,
} from "./config";

export type Device = govee.Device;
export type AudioSource = audio.Source;
export type Product = panels.Product;

export const loadConfig = async (): Promise<AppConfig> => normalize(await App.GetConfig());

/** Calls back with the config whenever it changes outside this window (the
 *  tray, the daemon, a hand edit); returns the unsubscribe. */
export const onConfigChanged = (cb: (cfg: AppConfig) => void) =>
  EventsOn("config-changed", (c: config.Config) => cb(normalize(c)));

/** Calls back when the window is about to close, so a pending edit can be saved
 *  first; the callback must call quit() when done. Returns the unsubscribe. */
export const onClosing = (cb: () => void) => EventsOn("closing", cb);
export const quit = App.Quit;

/** Calls back with a device's new brightness whenever the daemon announces
 *  one (the tray's scroll or presets, another window, a fresh read of the
 *  device); returns the unsubscribe. Silent when no daemon is running. */
export const onBrightnessChanged = (cb: (ip: string, percent: number) => void) =>
  EventsOn("brightness-changed", (e: { ip: string; value: number }) => cb(e.ip, e.value));

/** The recommended setup for a device just added, from the same values the
 *  daemon would use. */
export const defaultDevice = async (ip: string, model: string): Promise<DeviceSettings> =>
  normalizeDevice(await App.DefaultDevice(ip, model));
export const saveConfig = (cfg: AppConfig): Promise<void> =>
  App.SaveConfig(config.Config.createFrom(cfg));

export const clearRestoreToken = App.ClearRestoreToken;
export const discover = App.Discover;
export const identify = App.Identify;

// The layout override as currently edited, so pieces and blinking follow what
// the device will do once saved. undefined = derive it from the model.
const layoutArg = (layout?: LayoutConfig) =>
  (layout ? config.LayoutConfig.createFrom(layout) : null) as config.LayoutConfig;

export const pieces = async (model: string, layout?: LayoutConfig): Promise<PieceInfo[]> =>
  (await App.Pieces(model, layoutArg(layout))).map((p) => ({
    name: p.name,
    canLie: p.canLie,
    side: p.side as Side,
    crop: [p.crop?.[0] ?? 0, p.crop?.[1] ?? 0],
    canSwitch: !!p.canSwitch,
    colorSegments: p.colorSegments ?? [],
  }));

export const blinkPiece = (ip: string, model: string, layout: LayoutConfig | undefined, piece: number) =>
  App.BlinkPiece(ip, model, layoutArg(layout), piece);

export const blinkDevice = (ip: string, model: string, layout: LayoutConfig | undefined) =>
  App.BlinkDevice(ip, model, layoutArg(layout));

export type { Placement };

export type SceneCategory = sceneModels.Category;
export type Scene = sceneModels.Scene;

// One catalog request per model per window.
const catalogs = new Map<string, Promise<SceneCategory[]>>();

export function loadScenes(model: string): Promise<SceneCategory[]> {
  const key = modelKey(model);
  let c = catalogs.get(key);
  if (!c) {
    c = App.Scenes(key);
    c.catch(() => catalogs.delete(key)); // let a later visit try again
    catalogs.set(key, c);
  }
  return c;
}

// Icons are shared between tiles and re-renders; "" means no icon.
const sceneIcons = new Map<string, Promise<string>>();

export function sceneIcon(url: string): Promise<string> {
  if (!url) return Promise.resolve("");
  let icon = sceneIcons.get(url);
  if (!icon) {
    icon = App.SceneIcon(url).catch(() => "");
    sceneIcons.set(url, icon);
  }
  return icon;
}

export const audioSources = App.AudioSources;

// Reading a device's state binds :4002, so two reads at once fail one another
// (as does a read during a scan). Every read goes through this one line, a
// failure not holding up the ones behind it.
let readLine: Promise<unknown> = Promise.resolve();
const queued = <T>(read: () => Promise<T>): Promise<T> => {
  const result = readLine.then(read);
  readLine = result.catch(() => {});
  return result;
};

export const getBrightness = (ip: string) => queued(() => App.DeviceBrightness(ip));
export const setBrightness = App.SetBrightness;
export const getPower = (ip: string) => queued(() => App.DeviceOn(ip));

/** The Govee app's default color list. */
const RAINBOW = ["#ff0000", "#ff7f00", "#ffff00", "#00ff00", "#0000ff", "#00ffff", "#8b00ff"];

export const features = async (model: string): Promise<Features> => {
  const f = await App.Features(model);
  return {
    musicPresets: (f.musicPresets ?? []).map((p) => ({
      name: p.name,
      label: p.label,
      colorList: !!p.colorList,
      style: !!p.style,
    })),
    segmentColors: f.segmentColors ?? 0,
    diyStyles: (f.diyStyles ?? []).map((s) => ({ name: s.name, label: s.label })),
    diyCombos: !!f.diy?.combos,
  };
};
export const setPower = App.SetPower;

/** Calls back whenever the daemon announces a device switched on or off;
 *  returns the unsubscribe. Silent when no daemon is running. */
export const onPowerChanged = (cb: (ip: string, on: boolean) => void) =>
  EventsOn("power-changed", (e: { ip: string; value: boolean }) => cb(e.ip, e.value));

// Models are matched the way the Go catalog matches them.
const modelKey = (model: string) => model.trim().toUpperCase();

// The catalog can't change while the window is open, so it's fetched once and
// shared by every component that labels a device.
let products: Promise<Map<string, Product>> | undefined;

export function loadProducts(): Promise<Map<string, Product>> {
  products ??= App.Products().then((list) => new Map(list.map((p) => [modelKey(p.model), p])));
  return products;
}

export const productFor = (all: Map<string, Product>, model: string) => all.get(modelKey(model));

// One request per model per window: a device appears in the list and the header
// at once, and both should share the download. "" means no picture.
const images = new Map<string, Promise<string>>();
// The pictures already loaded, so a component drawn in a hurry (a drag
// preview, snapshotted the moment it renders) can have one straight away.
const loaded = new Map<string, string>();

export function deviceImage(model: string): Promise<string> {
  const key = modelKey(model);
  let img = images.get(key);
  if (!img) {
    img = App.DeviceImage(key)
      .catch(() => "")
      .then((src) => {
        loaded.set(key, src);
        return src;
      });
    images.set(key, img);
  }
  return img;
}

/** The picture if it has already loaded, else "". */
export const loadedDeviceImage = (model: string) => loaded.get(modelKey(model)) ?? "";

// normalize fills in what an older or partial config file may be missing, so the
// components can treat every field as present.
function normalize(c: config.Config): AppConfig {
  return {
    devices: (c.devices ?? []).map(normalizeDevice),
    session: {
      onLock: (c.session?.onLock as OnLock) || "off",
      onExit: (c.session?.onExit as OnExit) || "off",
    },
    capture: {
      restoreToken: c.capture?.restoreToken || undefined,
      audioSource: c.capture?.audioSource ?? "",
    },
  };
}

export function normalizeDevice(c: config.DeviceConfig): DeviceSettings {
  const th = c.audio.bassBounce.theme ?? {};
  return {
    ip: c.ip ?? "",
    model: c.model ?? "",
    name: c.name || undefined,
    placement: (c.placement ?? []).map((p) => ({
      side: (p.side as Side) || "left",
      lying: !!p.lying,
      reversed: !!p.reversed,
      off: !!p.off,
    })),
    mode: (c.mode as Mode) || "off",
    deviceMode: (c.deviceMode as DeviceMode) || undefined,
    video: { ...c.video },
    audio: {
      ...c.audio,
      effect: c.audio.effect || "bassBounce",
      bassBounce: { ...c.audio.bassBounce, theme: { preset: th.preset, gradient: th.gradient } },
    },
    layout: c.layout && { segments: c.layout.segments, bars: c.layout.bars ?? [] },
    scene: c.scene && { name: c.scene.name, code: c.scene.code, param: c.scene.param ?? "" },
    music: {
      preset: c.music?.preset || "vivid",
      sensitivity: c.music?.sensitivity ?? 50,
      soft: !!c.music?.soft,
      fixedColor: !!c.music?.fixedColor,
      pieceColors: c.music?.pieceColors ?? [],
      colors: c.music?.colors?.length ? c.music.colors : [...RAINBOW],
    },
    color: {
      segments: c.color?.segments?.length
        ? c.color.segments.map((s) => ({ color: s.color, kelvin: s.kelvin ?? 0, brightness: s.brightness || 100 }))
        : [{ color: "#ffffff", kelvin: 0, brightness: 100 }],
    },
    diy: {
      effects: c.diy?.effects?.length ? c.diy.effects : ["fade"],
      colors: c.diy?.colors?.length ? c.diy.colors : [...RAINBOW],
      speed: c.diy?.speed ?? 50,
    },
  };
}
