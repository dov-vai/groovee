import { useCallback, useEffect, useRef, useState } from "react";
import { getBrightness, onBrightnessChanged, setBrightness } from "../api";

// Brightness is a one-off device command, not synced config — the device
// persists its own level. So it behaves like the tray's scroll-to-dim rather
// than like the rest of this window: moving the slider goes straight to the
// bars, not through the config file and the daemon.
//
// The push waits for the slider to settle. Dragging from 20 to 80 would
// otherwise put sixty UDP commands on the wire to land on the one that matters.
//
// The real level is read back from the device where possible, so the slider
// shows what the bars are actually doing rather than whatever this window last
// sent. That read has to bind :4002 and fails while a scan holds it, so the last
// value stays cached locally as a fallback.
const KEY = "govee-brightness";
const SETTLE_MS = 250;
/** The daemon announces every change back, this window's own included. One
 *  arriving this soon after the slider moved is an echo of an earlier step of
 *  the drag, and following it would snap the slider back. */
const ECHO_MS = 1500;

export interface Brightness {
  percent: number;
  /** Moves the slider and, once it settles, tells the device. */
  set: (percent: number) => void;
  /** Moves the slider to the device's actual level; keeps the cached value on failure. */
  syncFromDevice: (ip: string) => Promise<void>;
}

export function useBrightness(ip: string): Brightness {
  const [percent, setPercent] = useState(() => {
    const cached = parseInt(localStorage.getItem(KEY) ?? "", 10);
    return Number.isFinite(cached) ? cached : 100;
  });

  // Read at send time so a device picked mid-drag still gets the command.
  const target = useRef(ip);
  target.current = ip;
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const lastSet = useRef(0); // when the slider was last moved here

  useEffect(() => () => clearTimeout(timer.current), []);

  // Follow changes made elsewhere: the tray, another window, the device.
  useEffect(
    () =>
      onBrightnessChanged((pct) => {
        if (Date.now() - lastSet.current < ECHO_MS) return;
        setPercent(pct);
        localStorage.setItem(KEY, String(pct));
      }),
    [],
  );

  const set = useCallback((next: number) => {
    lastSet.current = Date.now();
    setPercent(next);
    localStorage.setItem(KEY, String(next));
    clearTimeout(timer.current);
    timer.current = setTimeout(() => {
      if (!target.current) return;
      // The device may be unreachable; the slider still reflects the intent.
      void setBrightness(target.current, next).catch(() => {});
    }, SETTLE_MS);
  }, []);

  // Deliberately not called on every device-field keystroke: this is a UDP round
  // trip. Call it once a device is settled — after a scan, or when one is picked.
  const syncFromDevice = useCallback(async (deviceIp: string) => {
    if (!deviceIp) return;
    let pct = 0;
    try {
      pct = await getBrightness(deviceIp);
    } catch {
      return; // keep the cached value
    }
    if (pct <= 0) return; // unreachable, or :4002 was busy
    setPercent(pct);
    localStorage.setItem(KEY, String(pct));
  }, []);

  return { percent, set, syncFromDevice };
}
