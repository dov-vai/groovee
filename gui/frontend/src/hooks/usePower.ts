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

/** How long a failed read waits before its one retry. */
const RETRY_MS = 1000;

/** Whether each device is switched on, for the Your setup drawing: one read per
 *  address once `ready` (a scan holds :4002, which reads bind too), then the
 *  daemon's announcements, and everything again when the window regains focus.
 *  An address not in the map is unknown.
 *
 *  Reads go through api's one line, so they never overlap each other or the
 *  selected device's. They also aren't dropped when the effect runs again
 *  (a device was added): their results land as long as the window is up. */
export function usePowers(ips: string[], ready = true): Record<string, boolean | undefined> {
  const [powers, setPowers] = useState<Record<string, boolean | undefined>>({});
  const asked = useRef(new Set<string>());
  const mounted = useRef(true);
  const key = ips.join(",");
  const current = useRef(key);
  current.current = key;

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  // `overwrite` is for a re-read of what is already known; a first read must
  // not undo an announcement that arrived while it was waiting.
  const read = useCallback(async (ip: string, overwrite: boolean) => {
    for (let attempt = 0; attempt < 2; attempt++) {
      if (attempt) await new Promise((r) => setTimeout(r, RETRY_MS));
      try {
        const on = await getPower(ip);
        if (mounted.current) setPowers((p) => (!overwrite && ip in p ? p : { ...p, [ip]: on }));
        return;
      } catch {
        // unreachable, or :4002 busy: once more, then unknown
      }
    }
    asked.current.delete(ip); // the next run, or a refocus, tries again
  }, []);

  useEffect(() => {
    if (!ready) return;
    for (const ip of key.split(",")) {
      if (!ip || asked.current.has(ip)) continue;
      asked.current.add(ip);
      void read(ip, false);
    }
  }, [key, ready, read]);

  // A switch made from the tray while the window was behind announces itself
  // only if the daemon is running; coming back is when to look again.
  useEffect(() => {
    if (!ready) return;
    const refresh = () =>
      current.current.split(",").forEach((ip) => ip && void read(ip, true));
    window.addEventListener("focus", refresh);
    return () => window.removeEventListener("focus", refresh);
  }, [ready, read]);

  useEffect(() => onPowerChanged((ip, on) => setPowers((p) => ({ ...p, [ip]: on }))), []);

  return powers;
}
