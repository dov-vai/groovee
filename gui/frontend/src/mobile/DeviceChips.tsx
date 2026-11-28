import { useEffect, useRef, useState } from "react";
import { DotsThreeVerticalIcon, PlusIcon } from "@phosphor-icons/react";
import { Button, Card, Popover, Separator } from "@heroui/react";
import { blinkDevice, type Product } from "../api";
import type { DeviceAddress, DeviceSettings } from "../config";
import { AddDevice } from "../components/AddDevice";
import { DeviceActions } from "../components/DeviceActions";
import { DeviceIcon, useProduct } from "../components/DeviceIcon";
import type { Discovery } from "../components/DeviceList";
import { SectionHeading, cx } from "../components/ui";

// The phone's stand-in for Your setup: a row of chips, one per device, each
// with Govee's picture of it, its name, and whether it's on with what it last
// played. Tap a chip to pick the device the rest of the screen edits; ⋮ or a
// long-press opens what can be done to the device itself, without picking it.
// The dashed + at the end adds one, the same way + Add does on the desktop.
//
// What a chip says is playing is what this phone last sent: the lights can be
// asked whether they're on, not what they play.

/** How long a press is held before it opens the chip's menu, in ms. */
const LONG_PRESS_MS = 500;
/** How far a finger moves before a press counts as scrolling the row, in px. */
const MOVE_SLOP = 8;

/** What a device is playing, in a word; nothing while it plays nothing. */
const playingLabel = (d: DeviceSettings): string => {
  switch (d.mode) {
    case "scene":
      return d.scene?.name || "Scene";
    case "music":
      return "Music";
    case "color":
      return "Colour";
    case "diy":
      return "DIY";
    default:
      return "";
  }
};

/** Its own name, else the catalog's, else the model. */
const nameOf = (d: DeviceSettings, product: Product | undefined) =>
  d.name || product?.name || d.model;

export function DeviceChips({
  devices,
  selectedIp,
  powers,
  discovery,
  onSelect,
  onAdd,
  onRescan,
  onRename,
  onChangeAddress,
  onRemove,
}: {
  devices: DeviceSettings[];
  selectedIp: string;
  /** Whether each device is switched on; absent until read. */
  powers: Record<string, boolean | undefined>;
  discovery: Discovery;
  onSelect: (ip: string) => void;
  onAdd: (ip: string, model: string) => void;
  onRescan: () => void;
  /** An empty name clears it. */
  onRename: (ip: string, name: string) => void;
  onChangeAddress: (ip: string, to: DeviceAddress) => void;
  onRemove: (ip: string) => void;
}) {
  return (
    <Card className="mb-3.5 p-4">
      <SectionHeading>Devices</SectionHeading>
      {/* Runs to the card's edges, so a chip scrolled off goes under them
          rather than stopping short of them. */}
      <div className="-mx-4 flex gap-2 overflow-x-auto px-4 py-1">
        {devices.map((d) => (
          <Chip
            device={d}
            isOn={powers[d.ip] === true}
            isSelected={d.ip === selectedIp}
            key={d.ip}
            onChangeAddress={(to) => onChangeAddress(d.ip, to)}
            onRemove={() => onRemove(d.ip)}
            onRename={(name) => onRename(d.ip, name)}
            onSelect={() => onSelect(d.ip)}
          />
        ))}
        <AddDevice
          addedIps={devices.map((d) => d.ip)}
          discovery={discovery}
          host="this phone"
          trigger={
            <Button
              isIconOnly
              aria-label="Add a device"
              className="h-full min-h-[5.25rem] w-11 shrink-0 rounded-xl border-[1.5px] border-dashed border-border bg-transparent text-xl text-accent"
              variant="ghost"
            >
              <PlusIcon weight="bold" />
            </Button>
          }
          onAdd={onAdd}
          onRescan={onRescan}
        />
      </div>
    </Card>
  );
}

/** One device: a tap picks it; ⋮ or a long-press opens its menu. */
function Chip({
  device,
  isOn,
  isSelected,
  onSelect,
  onRename,
  onChangeAddress,
  onRemove,
}: {
  device: DeviceSettings;
  isOn: boolean;
  isSelected: boolean;
  onSelect: () => void;
  onRename: (name: string) => void;
  onChangeAddress: (to: DeviceAddress) => void;
  onRemove: () => void;
}) {
  const product = useProduct(device.model);
  const name = nameOf(device, product);
  const playing = playingLabel(device);
  const [menuOpen, setMenuOpen] = useState(false);
  const spot = useRef<HTMLDivElement>(null);
  const press = useLongPress(() => setMenuOpen(true));

  return (
    <div className="relative shrink-0" ref={spot}>
      {/* Named by its text, so the on/off and what's playing are read out too. */}
      <button
        aria-pressed={isSelected}
        className={cx(
          "flex min-w-[7.5rem] flex-col items-start rounded-xl border-[1.5px] bg-surface-secondary py-2 pr-6 pl-2.5 text-left outline-none transition-colors select-none [-webkit-touch-callout:none] focus-visible:ring-2 focus-visible:ring-accent",
          isSelected ? "border-accent bg-accent/10" : "border-transparent",
        )}
        type="button"
        onClick={() => !press.fired() && onSelect()}
        onContextMenu={(e) => {
          // A long-press's own menu (or a right-click): the chip's menu instead.
          e.preventDefault();
          setMenuOpen(true);
        }}
        {...press.handlers}
      >
        <DeviceIcon className="mb-1.5" model={device.model} product={product} />
        <span className="text-sm font-medium whitespace-nowrap">{name}</span>
        <span className="mt-0.5 flex min-h-4 items-center gap-1.5 font-mono text-[0.6875rem] whitespace-nowrap text-muted">
          <span
            className={cx("size-1.5 shrink-0 rounded-full", isOn ? "bg-success" : "bg-muted/60")}
          >
            <span className="sr-only">{isOn ? "(on)" : "(off)"}</span>
          </span>
          {playing}
        </span>
      </button>

      <button
        aria-expanded={menuOpen}
        aria-haspopup="dialog"
        aria-label={`${name} menu`}
        className="absolute top-0 right-0 grid size-9 place-items-center rounded-full text-muted outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-accent"
        type="button"
        onClick={() => setMenuOpen(true)}
      >
        <DotsThreeVerticalIcon weight="bold" />
      </button>

      <Popover isOpen={menuOpen} onOpenChange={setMenuOpen}>
        <Popover.Content placement="bottom" triggerRef={spot}>
          <Popover.Arrow />
          <Popover.Dialog className="max-h-[inherit] w-64 overflow-y-auto p-3">
            <p className="text-sm font-semibold">{name}</p>
            <p className="text-xs text-muted">
              {device.model} · <span className="font-mono">{device.ip}</span>
            </p>
            <Separator className="my-2" />
            <DeviceActions
              device={device}
              productName={product?.name}
              removeLabel="Remove"
              onBlink={() => blinkDevice(device.ip, device.model, device.layout)}
              onChangeAddress={onChangeAddress}
              onRemove={() => {
                setMenuOpen(false);
                onRemove();
              }}
              onRename={onRename}
            />
          </Popover.Dialog>
        </Popover.Content>
      </Popover>
    </div>
  );
}

/** Calls onLongPress once a press has been held LONG_PRESS_MS without the
 *  finger moving off (scrolling the row) or lifting. fired() tells the click
 *  that ends such a press apart from a tap, once. */
function useLongPress(onLongPress: () => void) {
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const start = useRef({ x: 0, y: 0 });
  const didFire = useRef(false);
  const cancel = () => clearTimeout(timer.current);
  useEffect(() => () => clearTimeout(timer.current), []);
  return {
    fired: () => {
      const f = didFire.current;
      didFire.current = false;
      return f;
    },
    handlers: {
      onPointerDown: (e: React.PointerEvent) => {
        if (e.button !== 0) return;
        didFire.current = false;
        start.current = { x: e.clientX, y: e.clientY };
        cancel();
        timer.current = setTimeout(() => {
          didFire.current = true;
          onLongPress();
        }, LONG_PRESS_MS);
      },
      onPointerMove: (e: React.PointerEvent) => {
        if (Math.hypot(e.clientX - start.current.x, e.clientY - start.current.y) > MOVE_SLOP) cancel();
      },
      onPointerUp: cancel,
      onPointerCancel: cancel,
      onPointerLeave: cancel,
    },
  };
}
