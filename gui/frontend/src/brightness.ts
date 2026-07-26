import { SetBrightness } from "./api";
import { state } from "./state";
import { $ } from "./dom";

// Brightness is a one-off device command, not synced config (the device persists
// its own brightness). The slider just tracks a value; it's pushed on Save, so
// Save stays the single commit point for the whole window. The device's actual
// level can't be read back while :4002 is busy, so the slider is set-only and
// remembers its last value locally.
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
