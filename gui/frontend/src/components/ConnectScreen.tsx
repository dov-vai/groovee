import { ArrowsClockwiseIcon } from "@phosphor-icons/react";
import { Button, Card, Spinner } from "@heroui/react";
import type { DeviceAddress, DeviceConfig } from "../config";
import { DeviceList, type Discovery } from "./DeviceList";
import { ManualAddress } from "./ManualAddress";
import { CollapsibleSection } from "./ui";

// Nothing in this window means anything without a device to send it to, so
// until one is chosen this is the whole window. Picking a light is the only
// thing on offer; the settings appear once there's something to apply them to.

export function ConnectScreen({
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
  return (
    <Card className="p-5">
      <h2 className="text-base font-semibold">Choose your lights</h2>
      <p className="mt-1 mb-4 text-sm leading-relaxed text-muted">
        Pick the Govee device this window controls. It needs LAN Control switched on in the Govee
        app, and to be on the same network as this machine.
      </p>

      <DeviceList
        {...discovery}
        className="gap-2"
        selectedIp={device.ip}
        onSelect={onSelect}
      />

      <div className="mt-4">
        <Button isPending={discovery.scanning} variant="outline" onPress={onRescan}>
          {discovery.scanning ? <Spinner color="current" size="sm" /> : <ArrowsClockwiseIcon />}
          {discovery.scanning ? "Scanning" : "Scan again"}
        </Button>
      </div>

      <CollapsibleSection title="Enter an address instead">
        <ManualAddress device={device} onApply={onManualChange} />
      </CollapsibleSection>
    </Card>
  );
}
