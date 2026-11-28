import { useRef, useState } from "react";
import { DotsThreeVerticalIcon } from "@phosphor-icons/react";
import { Button, Card, Dropdown, Input, Label, Popover, TextField } from "@heroui/react";
import type { DeviceAddress, DeviceSettings, LayoutConfig } from "../config";
import { AddDevice } from "./AddDevice";
import { DeviceIcon, useProduct } from "./DeviceIcon";
import type { Discovery } from "./DeviceList";
import { ManualAddress } from "./ManualAddress";
import { PlayingDot, SectionHeading, cx } from "./ui";

// The devices in the setup, as tiles. Left-click picks the one everything below
// configures; right-click, or the ⋮ button, opens what can be done to a device
// itself: blink it, rename it, move it to another address, take it out.
//
// Each tile says what its device is doing, so every light can be read without
// selecting it.

/** What a device is doing, in a word. */
const modeLabel = (d: DeviceSettings): string => {
  switch (d.mode) {
    case "video":
      return "Video";
    case "audio":
      return "Audio";
    case "scene":
      return d.scene?.name || "Scene";
    case "music":
      return "Music";
    case "color":
      return "Color";
    case "diy":
      return "DIY";
    default:
      return "Off";
  }
};

export function MySetup({
  devices,
  selectedIp,
  powers,
  discovery,
  onSelect,
  onAdd,
  onRename,
  onChangeAddress,
  onRemove,
  onBlink,
  onRescan,
}: {
  devices: DeviceSettings[];
  selectedIp: string;
  /** Whether each device is switched on; unknown (absent) counts as on. */
  powers: Record<string, boolean | undefined>;
  discovery: Discovery;
  onSelect: (ip: string) => void;
  onAdd: (ip: string, model: string) => void;
  /** An empty name clears it. */
  onRename: (ip: string, name: string) => void;
  onChangeAddress: (ip: string, to: DeviceAddress) => void;
  onRemove: (ip: string) => void;
  onBlink: (ip: string, model: string, layout: LayoutConfig | undefined) => void;
  onRescan: () => void;
}) {
  return (
    <Card className="mb-3.5 p-4">
      <SectionHeading
        action={
          <AddDevice
            addedIps={devices.map((d) => d.ip)}
            discovery={discovery}
            onAdd={onAdd}
            onRescan={onRescan}
          />
        }
      >
        My setup
      </SectionHeading>
      <ul className="grid grid-cols-1 gap-2 sm:grid-cols-2">
        {devices.map((d) => (
          <li className="min-w-0" key={d.ip}>
            <DeviceTile
              device={d}
              isOn={powers[d.ip] !== false}
              selected={d.ip === selectedIp}
              onBlink={() => onBlink(d.ip, d.model, d.layout)}
              onChangeAddress={(to) => onChangeAddress(d.ip, to)}
              onRemove={() => onRemove(d.ip)}
              onRename={(name) => onRename(d.ip, name)}
              onSelect={() => onSelect(d.ip)}
            />
          </li>
        ))}
      </ul>
    </Card>
  );
}

/** The small popovers a menu entry opens, in place of the menu. */
type Panel = "rename" | "address";

function DeviceTile({
  device,
  isOn,
  selected,
  onSelect,
  onBlink,
  onRename,
  onChangeAddress,
  onRemove,
}: {
  device: DeviceSettings;
  isOn: boolean;
  selected: boolean;
  onSelect: () => void;
  onBlink: () => void;
  onRename: (name: string) => void;
  onChangeAddress: (to: DeviceAddress) => void;
  onRemove: () => void;
}) {
  const product = useProduct(device.model);
  const [menuOpen, setMenuOpen] = useState(false);
  const [panel, setPanel] = useState<Panel | null>(null);
  const tile = useRef<HTMLDivElement>(null);
  const name = device.name || product?.name || device.model || device.ip;
  const playing = device.mode !== "off" && isOn;

  // The popovers open once the menu has closed and handed focus back to the ⋮:
  // opened any sooner, the rename field takes focus, the menu then takes it
  // away, and the blur would save the name and close the popover at once.
  const afterMenu = useRef<Panel | null>(null);
  const act = (key: React.Key) => {
    if (key === "blink") onBlink();
    else if (key === "rename" || key === "address") afterMenu.current = key;
    else if (key === "remove") onRemove();
  };
  const menuChanged = (open: boolean) => {
    setMenuOpen(open);
    const next = afterMenu.current;
    if (open || !next) return;
    afterMenu.current = null;
    setTimeout(() => setPanel(next), 0);
  };

  return (
    <div
      className={cx(
        "relative rounded-xl border bg-background transition-[opacity,border-color] hover:border-accent/60",
        selected ? "border-accent ring-1 ring-accent" : "border-border",
        !isOn && "opacity-60",
      )}
      ref={tile}
      onContextMenu={(e) => {
        e.preventDefault();
        setMenuOpen(true);
      }}
    >
      {/* The whole tile selects. The ⋮ is its sibling, not inside it: a button
          can't hold a button. */}
      <button
        aria-pressed={selected}
        className="flex w-full items-center gap-3 rounded-xl py-2.5 pr-10 pl-3 text-left outline-none focus-visible:ring-2 focus-visible:ring-accent"
        type="button"
        onClick={onSelect}
      >
        <DeviceIcon className="text-muted" model={device.model} product={product} />
        <span className="min-w-0">
          <span className="block truncate text-sm font-medium">{name}</span>
          <span className="flex items-center gap-1.5 text-xs text-muted">
            <span className="truncate">{modeLabel(device)}</span>
            {playing && <PlayingDot />}
          </span>
        </span>
      </button>

      <Dropdown isOpen={menuOpen} onOpenChange={menuChanged}>
        <Button
          isIconOnly
          aria-label={`${name} menu`}
          className="absolute top-1/2 right-1 -translate-y-1/2"
          size="sm"
          variant="ghost"
        >
          <DotsThreeVerticalIcon weight="bold" />
        </Button>
        <Dropdown.Popover>
          <Dropdown.Menu onAction={act}>
            <Dropdown.Item id="blink" textValue="Blink">
              <Label>Blink</Label>
            </Dropdown.Item>
            <Dropdown.Item id="rename" textValue="Rename">
              <Label>Rename…</Label>
            </Dropdown.Item>
            <Dropdown.Item id="address" textValue="Change address">
              <Label>Change address…</Label>
            </Dropdown.Item>
            <Dropdown.Item id="remove" textValue="Remove from setup" variant="danger">
              <Label>Remove from setup</Label>
            </Dropdown.Item>
          </Dropdown.Menu>
        </Dropdown.Popover>
      </Dropdown>

      {/* Anchored to the tile, since the menu that led here has closed. */}
      <Popover isOpen={panel !== null} onOpenChange={(open) => !open && setPanel(null)}>
        <Popover.Content placement="bottom" triggerRef={tile}>
          <Popover.Arrow />
          <Popover.Dialog className="w-[min(18rem,calc(100vw-2.5rem))] p-3">
            {panel === "rename" && (
              <RenameField
                name={device.name ?? ""}
                placeholder={product?.name || device.model}
                onDone={(next) => {
                  onRename(next);
                  setPanel(null);
                }}
              />
            )}
            {panel === "address" && (
              <ManualAddress
                device={device}
                onApply={(to) => {
                  onChangeAddress(to);
                  setPanel(null);
                }}
              />
            )}
          </Popover.Dialog>
        </Popover.Content>
      </Popover>
    </div>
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
  // Enter closes the popover, which blurs the field a moment later: save once.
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
