// Typed facade over the Wails-generated bindings. The generated files (wailsjs/)
// mirror the Go structs, so the types stay in sync with the backend
// automatically; `wails build` regenerates them.

import {
  GetConfig,
  SaveConfig,
  Defaults,
  Discover,
  Quit,
  SetBrightness,
  DeviceBrightness,
  AudioSources,
  ClearRestoreToken,
} from "../wailsjs/go/main/App";
import type { config, govee, audio } from "../wailsjs/go/models";

export type Config = config.Config;
export type Device = govee.Device;
export type AudioSource = audio.Source;

export {
  GetConfig,
  SaveConfig,
  Defaults,
  Discover,
  Quit,
  SetBrightness,
  DeviceBrightness,
  AudioSources,
  ClearRestoreToken,
};
