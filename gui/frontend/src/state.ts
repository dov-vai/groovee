import type { Config } from "./api";

// The single in-memory config the UI edits. main.ts fills cfg at boot (from
// GetConfig); every module mutates it in place, and save() sends it back.
export const state = {
  cfg: null as unknown as Config,
};
