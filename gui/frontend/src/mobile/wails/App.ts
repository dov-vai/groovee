// Stands in for wailsjs/go/main/App in the phone build (see vite.config.ts):
// the same functions, answered by the Go bridge instead of the desktop window.
import type * as Wails from "../../../wailsjs/go/main/App";
import { call } from "../bridge";

const unavailable = () => Promise.reject(new Error("not available on the phone"));

export const AudioSources: typeof Wails.AudioSources = unavailable;
export const ClearRestoreToken: typeof Wails.ClearRestoreToken = unavailable;
export const GetConfig: typeof Wails.GetConfig = unavailable;
export const Quit: typeof Wails.Quit = unavailable;
export const SaveConfig: typeof Wails.SaveConfig = unavailable;

export const BlinkDevice: typeof Wails.BlinkDevice = (ip, model, layout) => call("BlinkDevice", ip, model, layout);
export const BlinkPiece: typeof Wails.BlinkPiece = (ip, model, layout, piece) =>
  call("BlinkPiece", ip, model, layout, piece);
export const DefaultDevice: typeof Wails.DefaultDevice = (ip, model) => call("DefaultDevice", ip, model);
export const DeviceBrightness: typeof Wails.DeviceBrightness = (ip) => call("DeviceBrightness", ip);
export const DeviceImage: typeof Wails.DeviceImage = (model) => call("DeviceImage", model);
export const DeviceOn: typeof Wails.DeviceOn = (ip) => call("DeviceOn", ip);
export const Discover: typeof Wails.Discover = () => call("Discover");
export const Features: typeof Wails.Features = (model) => call("Features", model);
export const Identify: typeof Wails.Identify = (ip) => call("Identify", ip);
export const Pieces: typeof Wails.Pieces = (model, layout) => call("Pieces", model, layout);
export const Products: typeof Wails.Products = () => call("Products");
export const SceneIcon: typeof Wails.SceneIcon = (name) => call("SceneIcon", name);
export const Scenes: typeof Wails.Scenes = (model) => call("Scenes", model);
export const SetBrightness: typeof Wails.SetBrightness = (ip, percent) => call("SetBrightness", ip, percent);
export const SetPower: typeof Wails.SetPower = (ip, on) => call("SetPower", ip, on);
