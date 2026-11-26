import { Radio, RadioGroup, Spinner, Tooltip } from "@heroui/react";
import type { Device } from "../api";
import { DeviceIcon, useProduct } from "./DeviceIcon";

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

  // Two devices of the same model would otherwise look identical, so only
  // those rows bring their address up out of the tooltip.
  const perModel = new Map<string, number>();
  for (const d of devices) perModel.set(d.Model, (perModel.get(d.Model) ?? 0) + 1);

  return (
    <RadioGroup
      aria-label="Discovered devices"
      className={className}
      value={selectedIp}
      onChange={onSelect}
    >
      {devices.map((d) => (
        <DeviceRow
          device={d}
          key={d.MAC || d.IP}
          showAddress={(perModel.get(d.Model) ?? 0) > 1}
        />
      ))}
    </RadioGroup>
  );
}

// A row is the picture, the product name and the model code. The address and
// MAC are plumbing, so they wait in a tooltip, unless another row shares this
// model and the address is what tells them apart.
function DeviceRow({ device: d, showAddress }: { device: Device; showAddress: boolean }) {
  const product = useProduct(d.Model);
  const title = product?.name || d.Model || "Govee device";
  const detail = [product ? d.Model : "", showAddress ? d.IP : ""].filter(Boolean).join(" · ");

  return (
    <Tooltip closeDelay={0} delay={600}>
      {/* Hover-only: the radio inside is what takes focus, so the trigger
          mustn't add a second tab stop or wrap it in a button role. */}
      <Tooltip.Trigger role="presentation" tabIndex={-1}>
        <Radio value={d.IP}>
          <Radio.Content className="flex w-full items-center gap-3 rounded-lg border border-border bg-background px-3 py-2.5 transition-colors hover:border-accent/60 data-[selected=true]:border-accent">
            <Radio.Control>
              <Radio.Indicator />
            </Radio.Control>
            <DeviceIcon className="text-muted" model={d.Model} product={product} />
            <span className="min-w-0">
              <span className="block truncate text-sm font-medium">{title}</span>
              {detail && <span className="tabular block truncate text-xs text-muted">{detail}</span>}
            </span>
          </Radio.Content>
        </Radio>
      </Tooltip.Trigger>
      <Tooltip.Content showArrow>
        <Tooltip.Arrow />
        <span className="tabular block text-xs">{d.IP}</span>
        <span className="tabular block text-xs text-muted">{d.MAC}</span>
      </Tooltip.Content>
    </Tooltip>
  );
}
