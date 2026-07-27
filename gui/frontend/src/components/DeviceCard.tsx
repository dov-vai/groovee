import { useEffect, useRef } from "react";
import { ArrowsClockwiseIcon, CircleNotchIcon, LightbulbIcon, SunIcon } from "@phosphor-icons/react";
import type { Device } from "../api";
import type { DeviceConfig } from "../config";
import type { Brightness } from "../hooks/useBrightness";
import { useDiscovery } from "../hooks/useDiscovery";
import { Card, Slider, cx } from "./ui";

// Discovery-first device picker: scans when the window opens, lists what it
// found (each entry carries IP *and* model, so a pick fills both), with manual
// entry tucked behind the "Advanced" disclosure.

export function DeviceCard({
  device,
  brightness,
  onPick,
  onNoDevices,
}: {
  device: DeviceConfig;
  brightness: Brightness;
  onPick: (d: Device) => void;
  /** Called when a scan comes back empty and no device is configured. */
  onNoDevices: () => void;
}) {
  const { devices, error, scanning, scan } = useDiscovery();

  const rescan = async () => {
    const found = await scan();
    // Auto-select when there's exactly one device and none is chosen yet, so the
    // highlight always reflects real state (no "looks selected but isn't").
    const picked = found.length === 1 && !device.ip ? found[0] : null;
    if (picked) onPick(picked);
    else if (!found.length && !device.ip) onNoDevices();
    void brightness.syncFromDevice(picked?.IP ?? device.ip);
  };

  // Scan once, when the window opens; after that it's the Rescan button's job.
  const scanOnOpen = useRef(rescan);
  useEffect(() => {
    void scanOnOpen.current();
  }, []);

  const select = (d: Device) => {
    onPick(d);
    void brightness.syncFromDevice(d.IP);
  };

  return (
    <Card
      title="Device"
      icon={<LightbulbIcon />}
      action={
        <button className="ghost" onClick={() => void rescan()}>
          <ArrowsClockwiseIcon /> Rescan
        </button>
      }
    >
      <div className="devices">
        {scanning ? (
          <span className="empty">
            <CircleNotchIcon className="ico spin" /> Scanning…
          </span>
        ) : devices.length === 0 ? (
          <span className="empty">
            {error
              ? `Scan failed: ${error}`
              : "No devices found. Make sure LAN Control is enabled and you're on the same network, then Rescan, or enter an IP manually below."}
          </span>
        ) : (
          devices.map((d) => (
            <div
              key={d.MAC || d.IP}
              className={cx("dev", device.ip === d.IP && "sel")}
              onClick={() => select(d)}
            >
              <LightbulbIcon />
              <div>
                <div className="model">{d.Model || "Govee device"}</div>
                <div className="meta">
                  {d.IP} · {d.MAC}
                </div>
              </div>
            </div>
          ))
        )}
      </div>

      {device.ip && (
        <Slider
          className="brightness"
          label="Brightness"
          icon={<SunIcon />}
          min={1}
          max={100}
          step={1}
          value={brightness.percent}
          format={(v) => `${v}%`}
          onChange={brightness.set}
        />
      )}
    </Card>
  );
}
