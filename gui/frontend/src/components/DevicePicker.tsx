import { ArrowsClockwiseIcon, CaretDownIcon } from "@phosphor-icons/react";
import { Button, Popover, Spinner } from "@heroui/react";
import type { DeviceAddress, DeviceConfig } from "../config";
import { DeviceIcon, useProduct } from "./DeviceIcon";
import { DeviceList, type Discovery } from "./DeviceList";
import { ManualAddress } from "./ManualAddress";
import { CollapsibleSection, SectionHeading } from "./ui";

// Which lights this window is pointed at. It's identity, not a setting, so it
// sits in the header as one line you can click — the same place an account or
// workspace switcher would go — instead of taking a card at the top of the form.

export function DevicePicker({
  device,
  discovery,
  onSelect,
  onManualChange,
  onRescan,
}: {
  device: DeviceConfig;
  discovery: Discovery;
  onSelect: (ip: string) => void;
  onManualChange: (device: DeviceAddress) => void;
  onRescan: () => void;
}) {
  const product = useProduct(device.model);
  return (
    <Popover>
      <Popover.Trigger>
        <Button size="sm" variant="outline">
          <DeviceIcon className="text-accent" model={device.model} product={product} size="sm" />
          {/* Just the name here — the address is plumbing, and the popover
              spells it out the moment anyone needs to tell two bars apart. */}
          <span className="font-medium">{product?.name || device.model || "Govee device"}</span>
          <CaretDownIcon size="0.85em" />
        </Button>
      </Popover.Trigger>
      <Popover.Content placement="bottom end">
        <Popover.Arrow />
        <Popover.Dialog className="w-[min(20rem,calc(100vw-2.5rem))] p-3">
          <SectionHeading
            action={
              <Button
                isPending={discovery.scanning}
                size="sm"
                variant="ghost"
                onPress={onRescan}
              >
                {discovery.scanning ? <Spinner color="current" size="sm" /> : <ArrowsClockwiseIcon />}
                Scan
              </Button>
            }
          >
            On this network
          </SectionHeading>
          <DeviceList
            {...discovery}
            className="max-h-56 gap-1.5 overflow-y-auto"
            selectedIp={device.ip}
            onSelect={onSelect}
          />

          {/* The fallback for when a scan can't see the device, so it stays
              folded, the same way the connect screen offers it. */}
          <CollapsibleSection title="Enter an address instead">
            <ManualAddress device={device} onApply={onManualChange} />
          </CollapsibleSection>
        </Popover.Dialog>
      </Popover.Content>
    </Popover>
  );
}
