import { useCallback, useEffect, useRef, useState } from "react";
import { getPower, onPowerChanged, setPower } from "../api";

// Whether the device is switched on. Like brightness it isn't config: it's
// read from the device, followed when the daemon announces a change (a lock,
// the tray, another window), and set as a one-off command, through the daemon
// when it runs so it parks or resumes what plays.

/** An announcement this soon after a local switch is its own echo. */
const ECHO_MS = 1500;

export interface Power {
  /** undefined until read. */
  on: boolean | undefined;
  set: (on: boolean) => void;
  syncFromDevice: (ip: string) => Promise<void>;
}

export function usePower(ip: string): Power {
  const [on, setOn] = useState<boolean | undefined>(undefined);
  const lastSet = useRef(0);

  useEffect(
    () =>
      onPowerChanged((next) => {
        if (Date.now() - lastSet.current < ECHO_MS) return;
        setOn(next);
      }),
    [],
  );

  const set = useCallback(
    (next: boolean) => {
      lastSet.current = Date.now();
      setOn(next);
      if (ip) void setPower(ip, next).catch(() => {});
    },
    [ip],
  );

  const syncFromDevice = useCallback(async (deviceIp: string) => {
    if (!deviceIp) return;
    try {
      setOn(await getPower(deviceIp));
    } catch {
      // unreachable, or :4002 busy: keep what's shown
    }
  }, []);

  return { on, set, syncFromDevice };
}
