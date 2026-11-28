import { useRef, useState, type ReactNode } from "react";
import { Button, Input, Label, Spinner, TextField } from "@heroui/react";
import type { DeviceAddress, DeviceSettings } from "../config";
import { useBlink } from "../hooks/useBlink";
import { ManualAddress } from "./ManualAddress";
import { cx } from "./ui";

// The device's part of a piece's menu in Your setup: what can be done to the
// whole device the piece belongs to. Blink it to tell which is which, rename
// it, move it to another address, take it out of the setup.
//
// Renaming and changing the address open in place of the list, inside the same
// menu, so there's no second popover to juggle focus with.

/** What a list entry opens in place of the list. */
type Panel = "rename" | "address";

export function DeviceActions({
  device,
  hasBlink = true,
  productName,
  onBlink,
  onRename,
  onChangeAddress,
  onRemove,
  removeLabel = "Remove from setup",
}: {
  device: DeviceSettings;
  /** Off when the menu already blinks the device another way (its one piece). */
  hasBlink?: boolean;
  /** The catalog's name for the model, shown when the device has none. */
  productName: string | undefined;
  onBlink: () => Promise<void>;
  /** An empty name clears it. */
  onRename: (name: string) => void;
  onChangeAddress: (to: DeviceAddress) => void;
  onRemove: () => void;
  /** The remove entry's text, for where there's no setup to remove it from. */
  removeLabel?: string;
}) {
  const [panel, setPanel] = useState<Panel | null>(null);
  const blink = useBlink(onBlink);

  if (panel === "rename") {
    return (
      <RenameField
        name={device.name ?? ""}
        placeholder={productName || device.model}
        onDone={(name) => {
          onRename(name);
          setPanel(null);
        }}
      />
    );
  }

  if (panel === "address") {
    return (
      <div className="flex flex-col">
        <ManualAddress
          device={device}
          onApply={(to) => {
            onChangeAddress(to);
            setPanel(null);
          }}
        />
        <Button className="mt-1" size="sm" variant="ghost" onPress={() => setPanel(null)}>
          Cancel
        </Button>
      </div>
    );
  }

  return (
    <div className="-mx-1.5 flex flex-col">
      {hasBlink && (
        <>
          <Action isPending={blink.blinking} onPress={blink.run}>
            {blink.blinking && <Spinner color="current" size="sm" />}
            Blink the whole device
          </Action>
          {blink.error && <p className="px-1.5 text-xs text-danger">{blink.error}</p>}
        </>
      )}
      <Action onPress={() => setPanel("rename")}>Rename…</Action>
      <Action onPress={() => setPanel("address")}>Change address…</Action>
      <Action isDanger onPress={onRemove}>
        {removeLabel}
      </Action>
    </div>
  );
}

/** One entry of the list, styled like a menu item. */
function Action({
  isDanger,
  isPending,
  onPress,
  children,
}: {
  isDanger?: boolean;
  isPending?: boolean;
  onPress: () => void;
  children: ReactNode;
}) {
  return (
    <Button
      className={cx("justify-start px-1.5", isDanger && "text-danger")}
      isPending={isPending}
      size="sm"
      variant="ghost"
      onPress={onPress}
    >
      {children}
    </Button>
  );
}

/** Enter or leaving the field keeps the name; empty clears it, which brings
 *  back the product's own name. */
function RenameField({
  name,
  placeholder,
  onDone,
}: {
  name: string;
  placeholder: string;
  onDone: (name: string) => void;
}) {
  const [value, setValue] = useState(name);
  // Enter closes the field, which blurs it a moment later: save once.
  const done = useRef(false);
  const finish = () => {
    if (done.current) return;
    done.current = true;
    onDone(value.trim());
  };
  return (
    <TextField autoFocus aria-label="Device name" value={value} onChange={setValue}>
      <Label className="text-sm font-medium text-muted">Name</Label>
      <Input
        className="w-full text-[0.8125rem]"
        placeholder={placeholder}
        onBlur={finish}
        onKeyDown={(e) => e.key === "Enter" && finish()}
      />
    </TextField>
  );
}
