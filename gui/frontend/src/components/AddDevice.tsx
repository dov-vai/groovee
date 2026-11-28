import { useState, type ReactNode } from "react";
import { ArrowsClockwiseIcon, PlusIcon } from "@phosphor-icons/react";
import { Button, Popover, Spinner } from "@heroui/react";
import { DeviceList, type Discovery } from "./DeviceList";
import { ManualAddress } from "./ManualAddress";
import { CollapsibleSection, SectionHeading } from "./ui";

// The + Add button of the Your setup card: what is on this network, each found
// device with a + that adds it to the setup, and the typed address for when a
// scan can't see the device.
//
// Opening it looks again: what the network had when the window opened is out
// of date by then (a device just removed from the setup, one switched on since).
// The last results stay listed while the scan runs.
//
// The button that opens it is + Add unless the caller brings its own (the
// phone's dashed + chip).

export function AddDevice({
  addedIps,
  discovery,
  onAdd,
  onRescan,
  trigger,
  host,
}: {
  addedIps: string[];
  discovery: Discovery;
  onAdd: (ip: string, model: string) => void;
  onRescan: () => void;
  /** What opens it, in place of the + Add button: a pressable element. */
  trigger?: ReactNode;
  /** What groovee runs on, as the hints call it ("this machine" by default). */
  host?: string;
}) {
  const [open, setOpen] = useState(false);
  const openChanged = (next: boolean) => {
    setOpen(next);
    if (next && !discovery.scanning) onRescan();
  };
  return (
    <Popover isOpen={open} onOpenChange={openChanged}>
      <Popover.Trigger>
        {trigger ?? (
          <Button size="sm" variant="outline">
            <PlusIcon /> Add
          </Button>
        )}
      </Popover.Trigger>
      <Popover.Content placement="bottom end">
        <Popover.Arrow />
        <Popover.Dialog className="w-[min(20rem,calc(100vw-2.5rem))] p-3">
          <SectionHeading
            action={
              <Button isPending={discovery.scanning} size="sm" variant="ghost" onPress={onRescan}>
                {discovery.scanning ? <Spinner color="current" size="sm" /> : <ArrowsClockwiseIcon />}
                Scan
              </Button>
            }
          >
            On this network
          </SectionHeading>
          <DeviceList
            {...discovery}
            addedIps={addedIps}
            className="flex max-h-56 flex-col gap-1.5 overflow-y-auto"
            host={host}
            onAdd={onAdd}
          />

          {/* The fallback for when a scan can't see the device, so it stays
              folded, the same way the connect screen offers it. */}
          <CollapsibleSection title="Enter an address instead">
            <ManualAddress
              device={{ ip: "", model: "" }}
              onApply={(d) => {
                onAdd(d.ip, d.model);
                setOpen(false);
              }}
            />
          </CollapsibleSection>
        </Popover.Dialog>
      </Popover.Content>
    </Popover>
  );
}
