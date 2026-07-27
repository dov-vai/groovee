import { SetBrightness, DeviceBrightness } from "./api";
import { state } from "./state";
import { $ } from "./dom";

// Brightness is a one-off device command, not synced config (the device persists
// its own brightness). The slider just tracks a value; it's pushed on Save, so
// Save stays the single commit point for the whole window.
//
// The real level is read back from the device where possible, so the slider
// shows what the bars are actually doing rather than whatever this window last
// sent. That read needs :4002 and can lose it to a concurrent scan, so the last
// value stays cached locally as a fallback.
const KEY = "govee-brightness";

export function initBrightness(): void {
  const slider = $<HTMLInputElement>("br");
  const out = $("br-out");
  const saved = parseInt(localStorage.getItem(KEY) ?? "", 10);
  slider.value = String(Number.isFinite(saved) ? saved : 100);
  out.textContent = `${slider.value}%`;
  slider.addEventListener("input", () => {
    out.textContent = `${slider.value}%`;
  });
  refreshBrightness();
}

// sendBrightness pushes the current slider value to the device. Called from
// save() so brightness applies together with the config.
export async function sendBrightness(): Promise<void> {
  const ip = state.cfg.device.ip;
  if (!ip) return;
  const pct = parseInt($<HTMLInputElement>("br").value, 10);
  localStorage.setItem(KEY, String(pct));
  try {
    await SetBrightness(ip, pct);
  } catch {
    /* device may be unreachable; ignore */
  }
}

// refreshBrightness shows the slider only once a device is selected.
export function refreshBrightness(): void {
  $<HTMLElement>("brightness-field").hidden = !state.cfg.device.ip;
}

// syncBrightnessFromDevice moves the slider to the device's actual level.
//
// Deliberately not called from refreshBrightness: that runs on every keystroke
// in the manual IP field, and this is a UDP round trip. Call it once a device is
// settled — after a scan, or when one is picked.
export async function syncBrightnessFromDevice(): Promise<void> {
  const ip = state.cfg.device.ip;
  if (!ip) return;
  let pct = 0;
  try {
    pct = await DeviceBrightness(ip);
  } catch {
    return; // keep the cached value
  }
  if (pct <= 0) return; // unreachable, or :4002 was busy
  const slider = $<HTMLInputElement>("br");
  slider.value = String(pct);
  $("br-out").textContent = `${pct}%`;
  localStorage.setItem(KEY, String(pct));
}
