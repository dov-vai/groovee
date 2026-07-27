import { useCallback, useState } from "react";
import { getBrightness, setBrightness } from "../api";

// Brightness is a one-off device command, not synced config (the device persists
// its own brightness). The slider just tracks a value; it's pushed on Save, so
// Save stays the single commit point for the whole window.
//
// The real level is read back from the device where possible, so the slider
// shows what the bars are actually doing rather than whatever this window last
// sent. That read needs :4002 and can lose it to a concurrent scan, so the last
// value stays cached locally as a fallback.
const KEY = "govee-brightness";

export interface Brightness {
  percent: number;
  set: (percent: number) => void;
  /** Moves the slider to the device's actual level; keeps the cached value on failure. */
  syncFromDevice: (ip: string) => Promise<void>;
  /** Pushes the current value to the device. Called from save(). */
  send: (ip: string) => Promise<void>;
}

export function useBrightness(): Brightness {
  const [percent, setPercent] = useState(() => {
    const cached = parseInt(localStorage.getItem(KEY) ?? "", 10);
    return Number.isFinite(cached) ? cached : 100;
  });

  // Deliberately not called on every device-field keystroke: this is a UDP round
  // trip. Call it once a device is settled — after a scan, or when one is picked.
  const syncFromDevice = useCallback(async (ip: string) => {
    if (!ip) return;
    let pct = 0;
    try {
      pct = await getBrightness(ip);
    } catch {
      return; // keep the cached value
    }
    if (pct <= 0) return; // unreachable, or :4002 was busy
    setPercent(pct);
    localStorage.setItem(KEY, String(pct));
  }, []);

  const send = async (ip: string) => {
    if (!ip) return;
    localStorage.setItem(KEY, String(percent));
    try {
      await setBrightness(ip, percent);
    } catch {
      /* device may be unreachable; ignore */
    }
  };

  return { percent, set: setPercent, syncFromDevice, send };
}
