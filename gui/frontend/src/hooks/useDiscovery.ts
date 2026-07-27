import { useCallback, useState } from "react";
import { discover, type Device } from "../api";

// LAN discovery for the device picker. scan() also returns the devices it found,
// so the caller can act on a fresh result (auto-select, brightness read) without
// waiting for the state to land.
export interface Discovery {
  devices: Device[];
  error: string;
  scanning: boolean;
  scan: () => Promise<Device[]>;
}

export function useDiscovery(): Discovery {
  const [devices, setDevices] = useState<Device[]>([]);
  const [error, setError] = useState("");
  const [scanning, setScanning] = useState(false);

  const scan = useCallback(async () => {
    setScanning(true);
    setError("");
    let found: Device[] = [];
    try {
      found = (await discover()) ?? [];
    } catch (e) {
      setError(String(e));
    }
    setDevices(found);
    setScanning(false);
    return found;
  }, []);

  return { devices, error, scanning, scan };
}
