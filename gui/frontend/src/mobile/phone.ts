// The phone-only half of the bridge: the saved devices and playing one.
import { normalizeDevice } from "../api";
import { config } from "../../wailsjs/go/models";
import type { DeviceSettings } from "../config";
import { call } from "./bridge";

export const devices = async (): Promise<DeviceSettings[]> =>
  (await call<config.DeviceConfig[]>("Devices")).map(normalizeDevice);

export const saveDevices = async (list: DeviceSettings[]): Promise<void> => {
  await call("SaveDevices", list.map((d) => config.DeviceConfig.createFrom(d)));
};

export const play = async (d: DeviceSettings): Promise<void> => {
  await call("Play", config.DeviceConfig.createFrom(d));
};
