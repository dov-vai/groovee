import { ArrowsClockwiseIcon } from "@phosphor-icons/react";
import { Button, Card, Spinner } from "@heroui/react";
import { DeviceList, type Discovery } from "./DeviceList";
import { ManualAddress } from "./ManualAddress";
import { CollapsibleSection } from "./ui";

// Nothing in this window means anything without a device to send it to, so
// until one is added this is the whole window. Adding a light is the only
// thing on offer; the settings appear once there's something to apply them to.

export function ConnectScreen({
  discovery,
  onAdd,
  onRescan,
  controller = "this window",
  host = "this machine",
}: {
  discovery: Discovery;
  onAdd: (ip: string, model: string) => void;
  onRescan: () => void;
  /** What the lights are controlled from, as the text calls it. */
  controller?: string;
  /** What groovee runs on, as the text calls it. */
  host?: string;
}) {
  return (
    <Card className="p-5">
      <h2 className="text-base font-semibold">Add your lights</h2>
      <p className="mt-1 mb-4 text-sm leading-relaxed text-muted">
        Add the Govee devices {controller} controls. They need LAN Control switched on in the Govee
        app, and to be on the same network as {host}.
      </p>

      <DeviceList
        {...discovery}
        addedIps={[]}
        className="flex flex-col gap-2"
        host={host}
        onAdd={onAdd}
      />

      <div className="mt-4">
        <Button isPending={discovery.scanning} variant="outline" onPress={onRescan}>
          {discovery.scanning ? <Spinner color="current" size="sm" /> : <ArrowsClockwiseIcon />}
          {discovery.scanning ? "Scanning" : "Scan again"}
        </Button>
      </div>

      <CollapsibleSection title="Enter an address instead">
        <ManualAddress
          device={{ ip: "", model: "" }}
          onApply={(d) => onAdd(d.ip, d.model)}
        />
      </CollapsibleSection>
    </Card>
  );
}
