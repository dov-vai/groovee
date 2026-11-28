import { PlusIcon } from "@phosphor-icons/react";
import { Button, Spinner, Tooltip } from "@heroui/react";
import type { Device } from "../api";
import { DeviceIcon, useProduct } from "./DeviceIcon";

// The list of what discovery found, each with a + that adds it to the setup, or
// "Added" once it is there. It appears in two places — the Your setup card's Add
// popover and the connect screen — so it owns no state of its own.

export interface Discovery {
  devices: Device[];
  error: string;
  scanning: boolean;
}

export function DeviceList({
  devices,
  error,
  scanning,
  addedIps,
  onAdd,
  className,
  host = "this machine",
}: Discovery & {
  /** Addresses already in the setup. */
  addedIps: string[];
  onAdd: (ip: string, model: string) => void;
  className?: string;
  /** What groovee runs on, as the hints call it. */
  host?: string;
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
          : `Nothing answered. Turn on LAN Control in the Govee app, check ${host} is on the same network, then scan again.`}
      </p>
    );
  }

  // Two devices of the same model would otherwise look identical, so only
  // those rows bring their address up out of the tooltip.
  const perModel = new Map<string, number>();
  for (const d of devices) perModel.set(d.Model, (perModel.get(d.Model) ?? 0) + 1);

  return (
    <ul aria-label="Discovered devices" className={className}>
      {devices.map((d) => (
        <DeviceRow
          added={addedIps.includes(d.IP)}
          device={d}
          key={d.MAC || d.IP}
          showAddress={(perModel.get(d.Model) ?? 0) > 1}
          onAdd={() => onAdd(d.IP, d.Model)}
        />
      ))}
    </ul>
  );
}

// A row is the picture, the product name and the model code. The address and
// MAC are plumbing, so they wait in a tooltip, unless another row shares this
// model and the address is what tells them apart.
function DeviceRow({
  device: d,
  added,
  showAddress,
  onAdd,
}: {
  device: Device;
  added: boolean;
  showAddress: boolean;
  onAdd: () => void;
}) {
  const product = useProduct(d.Model);
  const title = product?.name || d.Model || "Govee device";
  const detail = [product ? d.Model : "", showAddress ? d.IP : ""].filter(Boolean).join(", ");

  return (
    <li className="flex items-center gap-3 rounded-lg border border-border bg-background px-3 py-2.5">
      <Tooltip closeDelay={0} delay={600}>
        {/* Hover-only: nothing in the trigger takes focus, so it mustn't add a
            tab stop. */}
        <Tooltip.Trigger className="flex min-w-0 flex-1 items-center gap-3" role="presentation" tabIndex={-1}>
          <DeviceIcon className="text-muted" model={d.Model} product={product} />
          <span className="min-w-0 text-left">
            <span className="block truncate text-sm font-medium">{title}</span>
            {detail && <span className="tabular block truncate text-xs text-muted">{detail}</span>}
          </span>
        </Tooltip.Trigger>
        <Tooltip.Content showArrow>
          <Tooltip.Arrow />
          <span className="tabular block text-xs">{d.IP}</span>
          <span className="tabular block text-xs text-muted">{d.MAC}</span>
        </Tooltip.Content>
      </Tooltip>
      {added ? (
        <span className="shrink-0 text-xs text-muted">Added</span>
      ) : (
        <Button isIconOnly aria-label={`Add ${title}`} size="sm" variant="outline" onPress={onAdd}>
          <PlusIcon />
        </Button>
      )}
    </li>
  );
}
