import { useCallback, useEffect, useRef, useState } from "react";
import { getPower, onPowerChanged, setPower } from "../api";

// Whether the device is switched on. Like brightness it isn't config: it's
// read from the device, followed when the daemon announces a change (a lock,
// the tray, another window), and set as a one-off command, through the daemon
// when it runs so it parks or resumes what plays.

/** An announcement of the value just switched to, this soon after, is its
 *  own echo. One of the other value is news (a pending save switched the
 *  lights back on, a lock) and is always followed. */
const ECHO_MS = 1500;

export interface Power {
  /** undefined until read. */
  on: boolean | undefined;
  set: (on: boolean) => void;
  syncFromDevice: (ip: string) => Promise<void>;
}

export function usePower(ip: string): Power {
  const [on, setOn] = useState<boolean | undefined>(undefined);
  const lastSet = useRef({ at: 0, on: true });

  // Another device's state is unknown until read; never show the previous one's.
  const currentIp = useRef(ip);
  useEffect(() => {
    currentIp.current = ip;
    setOn(undefined);
  }, [ip]);

  useEffect(
    () =>
      onPowerChanged((announcedIp, next) => {
        if (announcedIp !== ip) return; // another device's
        const last = lastSet.current;
        if (next === last.on && Date.now() - last.at < ECHO_MS) return;
        setOn(next);
      }),
    [ip],
  );

  const set = useCallback(
    (next: boolean) => {
      lastSet.current = { at: Date.now(), on: next };
      setOn(next);
      if (ip) void setPower(ip, next).catch(() => {});
    },
    [ip],
  );

  const syncFromDevice = useCallback(async (deviceIp: string) => {
    if (!deviceIp) return;
    try {
      const read = await getPower(deviceIp);
      if (deviceIp === currentIp.current) setOn(read);
    } catch {
      // unreachable, or :4002 busy: keep what's shown
    }
  }, []);

  return { on, set, syncFromDevice };
}
