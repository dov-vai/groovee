import { LightbulbIcon } from "@phosphor-icons/react";
import { Radio, RadioGroup, Spinner } from "@heroui/react";
import type { Device } from "../api";

// The list of what discovery found. It appears in two places — the header
// popover once a device is chosen, and the connect screen before one is — so it
// owns no state of its own.

export interface Discovery {
  devices: Device[];
  error: string;
  scanning: boolean;
}

export function DeviceList({
  devices,
  error,
  scanning,
  selectedIp,
  onSelect,
  className,
}: Discovery & {
  selectedIp: string;
  onSelect: (ip: string) => void;
  className?: string;
}) {
  if (scanning && devices.length === 0) {
    return (
      <p className="flex items-center gap-2.5 py-3 text-sm text-muted">
        <Spinner size="sm" /> Looking for lights on this network…
      </p>
    );
  }

  if (devices.length === 0) {
    return (
      <p className="py-2 text-sm leading-relaxed text-muted">
        {error
          ? `Scan failed: ${error}`
          : "Nothing answered. Turn on LAN Control in the Govee app, check this machine is on the same network, then scan again."}
      </p>
    );
  }

  return (
    <RadioGroup
      aria-label="Discovered devices"
      className={className}
      value={selectedIp}
      onChange={onSelect}
    >
      {devices.map((d) => (
        <Radio key={d.MAC || d.IP} value={d.IP}>
          <Radio.Content className="flex w-full items-center gap-3 rounded-lg border border-border bg-background px-3 py-2.5 transition-colors hover:border-accent/60 data-[selected=true]:border-accent">
            <Radio.Control>
              <Radio.Indicator />
            </Radio.Control>
            <LightbulbIcon className="shrink-0 text-muted" size="1.25em" />
            <span className="min-w-0">
              <span className="block text-sm font-medium">{d.Model || "Govee device"}</span>
              <span className="tabular block truncate text-xs text-muted">
                {d.IP} · {d.MAC}
              </span>
            </span>
          </Radio.Content>
        </Radio>
      ))}
    </RadioGroup>
  );
}
