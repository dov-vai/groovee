// Typed facade over the Wails-generated bindings. The generated files (wailsjs/)
// mirror the Go structs, so the types stay in sync with the backend
// automatically; `wails build` regenerates them.
//
// Config crosses this boundary in both directions: incoming configs are
// normalized into the plain AppConfig the UI edits (see config.ts), outgoing
// ones are handed back to the generated class so Wails marshals them as Go
// expects.

import * as App from "../wailsjs/go/main/App";
import { config } from "../wailsjs/go/models";
import type { audio, govee } from "../wailsjs/go/models";
import type { AppConfig, Edge, Mode, OnExit, OnLock } from "./config";

export type Device = govee.Device;
export type AudioSource = audio.Source;

export const loadConfig = async (): Promise<AppConfig> => normalize(await App.GetConfig());
export const loadDefaults = async (): Promise<AppConfig> => normalize(await App.Defaults());
export const saveConfig = (cfg: AppConfig): Promise<void> =>
  App.SaveConfig(config.Config.createFrom(cfg));

export const clearRestoreToken = App.ClearRestoreToken;
export const discover = App.Discover;
export const audioSources = App.AudioSources;
export const getBrightness = App.DeviceBrightness;
export const setBrightness = App.SetBrightness;

// normalize fills in what an older or partial config file may be missing, so the
// components can treat every field as present.
function normalize(c: config.Config): AppConfig {
  const th = c.audio.bassBounce.theme ?? {};
  return {
    device: { ip: c.device?.ip ?? "", model: c.device?.model ?? "" },
    mode: (c.mode as Mode) || "off",
    video: {
      ...c.video,
      mapping: (c.video.mapping ?? []).map((m) => ({
        edge: (m.edge as Edge) || "left",
        flip: !!m.flip,
      })),
    },
    audio: {
      ...c.audio,
      source: c.audio.source ?? "",
      effect: c.audio.effect || "bassBounce",
      bassBounce: { ...c.audio.bassBounce, theme: { preset: th.preset, gradient: th.gradient } },
    },
    session: {
      onLock: (c.session?.onLock as OnLock) || "off",
      onExit: (c.session?.onExit as OnExit) || "off",
    },
    layout: c.layout && { segments: c.layout.segments, bars: c.layout.bars ?? [] },
  };
}
