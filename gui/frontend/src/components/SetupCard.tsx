import { useEffect, useRef, useState, type ReactNode } from "react";
import { DotsThreeVerticalIcon } from "@phosphor-icons/react";
import { Card, Popover } from "@heroui/react";
import {
  blinkDevice,
  blinkPiece,
  pieces as fetchPieces,
  loadProducts,
  productFor,
  type Product,
} from "../api";
import {
  resolvePlacements,
  type DeviceAddress,
  type DeviceSettings,
  type LayoutConfig,
  type PieceInfo,
  type Placement,
  type Side,
} from "../config";
// The tray's white silhouette of the logo, the same file the daemon embeds.
import logoUrl from "../../../../assets/tray.png";
import { AddDevice } from "./AddDevice";
import { DeviceActions } from "./DeviceActions";
import type { Discovery } from "./DeviceList";
import { PieceMenu } from "./PieceMenu";
import { PiecePicture } from "./PiecePicture";
import { InfoTip, PlayingDot, SectionHeading, cx } from "./ui";

// Where the lights are: a small drawing of the screen with every piece of every
// device in the setup on the side it physically sits. Drag a piece to another
// side; click it to pick its device (the one the rest of the window edits);
// right-click it, or use the ⋮ under it, for its settings, which also hold what
// can be done to the device itself. Video samples the screen by this;
// reversing a piece also turns its audio fill around.
//
// Every piece says what its device is doing, so every light can be read
// without picking it.
//
// Dragging is done with plain pointer events, not the browser's drag and drop:
// WebKitGTK never sends the release after a native drop, so the next click in
// the window arrived without its press and buttons ignored it.

const SLOTS: { side: Side; area: string }[] = [
  { side: "above", area: "col-start-2 row-start-1" },
  { side: "left", area: "col-start-1 row-start-2" },
  { side: "right", area: "col-start-3 row-start-2" },
  { side: "below", area: "col-start-2 row-start-3" },
];

/** Which way a piece's menu opens from its slot: toward the screen, where the
 *  window has the most room. It flips if there isn't any. */
const MENU_PLACEMENT = {
  left: "right",
  right: "left",
  above: "bottom",
  below: "top",
} as const satisfies Record<Side, string>;

/** How far the pointer moves before a press on a piece becomes a drag, in px. */
const DRAG_THRESHOLD = 5;

const isHorizontal = (side: Side) => side === "above" || side === "below";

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

/** The device a piece's menu belongs to: its name, else the catalog's, with
 *  the model. */
const subtitleOf = (d: DeviceSettings, product: Product | undefined) => {
  const name = d.name || product?.name;
  return name ? `${name} (${d.model})` : d.model;
};

/** One piece of one device, as drawn. */
interface Placed {
  /** Unique across the setup: the device's address and the piece's index. */
  key: string;
  device: DeviceSettings;
  product: Product | undefined;
  piece: PieceInfo;
  index: number;
  placement: Placement;
}

interface Drag {
  key: string;
  over: Side | undefined;
}

/** Centers the floating piece on the pointer. */
const ghostAt = ({ x, y }: { x: number; y: number }) =>
  `translate(${x}px, ${y}px) translate(-50%, -50%)`;

/** The slot under a point, from the data-side attribute on the slots. */
const sideAt = (x: number, y: number) =>
  (document.elementFromPoint(x, y)?.closest("[data-side]")?.getAttribute("data-side") ??
    undefined) as Side | undefined;

/** The device catalog, once loaded. */
function useCatalog(): Map<string, Product> | undefined {
  const [catalog, setCatalog] = useState<Map<string, Product>>();
  useEffect(() => {
    let live = true;
    void loadProducts().then((all) => live && setCatalog(all));
    return () => {
      live = false;
    };
  }, []);
  return catalog;
}

/** Each device's pieces by address, following its model and layout override
 *  as edited. A device keeps showing its last pieces while new ones load. */
function usePiecesByDevice(devices: DeviceSettings[]): Record<string, PieceInfo[]> {
  const [byIp, setByIp] = useState<Record<string, PieceInfo[]>>({});
  // Stands in for the devices: an edit that doesn't change what the pieces
  // depend on (a placement, a mode) shouldn't refetch.
  const wanted = JSON.stringify(devices.map((d) => [d.ip, d.model, d.layout ?? null]));
  useEffect(() => {
    let live = true;
    const list = JSON.parse(wanted) as [string, string, LayoutConfig | null][];
    for (const [ip, model, layout] of list) {
      void fetchPieces(model, layout ?? undefined).then(
        (p) => live && setByIp((cur) => ({ ...cur, [ip]: p })),
      );
    }
    return () => {
      live = false;
    };
  }, [wanted]);
  return byIp;
}

export function SetupCard({
  devices,
  selectedIp,
  powers,
  discovery,
  onSelect,
  onAdd,
  onRescan,
  onPlacementChange,
  onRename,
  onChangeAddress,
  onRemove,
}: {
  devices: DeviceSettings[];
  selectedIp: string;
  /** Whether each device is switched on; unknown (absent) counts as on. */
  powers: Record<string, boolean | undefined>;
  discovery: Discovery;
  onSelect: (ip: string) => void;
  onAdd: (ip: string, model: string) => void;
  onRescan: () => void;
  /** Writes the placement of the device at ip, and only that device's. */
  onPlacementChange: (ip: string, placement: Placement[]) => void;
  /** An empty name clears it. */
  onRename: (ip: string, name: string) => void;
  onChangeAddress: (ip: string, to: DeviceAddress) => void;
  onRemove: (ip: string) => void;
}) {
  const catalog = useCatalog();
  const piecesByIp = usePiecesByDevice(devices);
  const [drag, setDrag] = useState<Drag | null>(null);
  // The floating piece is moved straight through the DOM: redrawing the card on
  // every pointer move made dragging choppy. React only hears about the drag
  // starting, the slot under the pointer changing, and the drop.
  const ghost = useRef<HTMLDivElement>(null);
  const pointer = useRef({ x: 0, y: 0 });
  // Set when a drag ends, so the release doesn't also count as a click.
  const justDragged = useRef(false);
  // Which piece's menu is open, by Placed key. It lives here, not in the piece,
  // because choosing another Side moves the piece into another slot, which
  // rebuilds it: a menu kept inside the piece would close and drop focus.
  const [openKey, setOpenKey] = useState<string | null>(null);

  // Every device's pieces with where they sit: devices in config order, each
  // device's pieces in its own order, so pieces sharing a slot keep their places.
  const setup = devices.map((device) => {
    const pieces = piecesByIp[device.ip] ?? [];
    return {
      device,
      pieces,
      product: catalog && productFor(catalog, device.model),
      placements: resolvePlacements(pieces, device.placement),
    };
  });
  const placed: Placed[] = setup.flatMap(({ device, pieces, product, placements }) =>
    pieces.map((piece, index) => ({
      key: `${device.ip}:${index}`,
      device,
      product,
      piece,
      index,
      placement: placements[index],
    })),
  );
  // With one device it's always the selected one, so marking it says nothing.
  const markSelected = devices.length > 1;

  // Every edit writes every piece's placement of that device, so what's saved
  // is what's shown.
  const edit = (ip: string, i: number, patch: Partial<Placement>) => {
    const own = setup.find((s) => s.device.ip === ip);
    if (!own) return;
    onPlacementChange(
      ip,
      own.placements.map((p, j) => (j === i ? { ...p, ...patch } : p)),
    );
  };
  // Moving to a side lays a piece flat above or below the screen when it can,
  // and stands it up at the sides; the menu can override that afterwards.
  const moveTo = ({ device, piece, index }: Placed, side: Side) =>
    edit(device.ip, index, { side, lying: piece.canLie && isHorizontal(side) });

  // A press on a piece becomes a drag once the pointer has moved a little;
  // until then it's a click, which opens the piece's menu.
  const startPress = (item: Placed, e: React.PointerEvent) => {
    if (e.button !== 0) return;
    const x0 = e.clientX;
    const y0 = e.clientY;
    let dragging = false;
    let over: Side | undefined;

    const move = (ev: PointerEvent) => {
      if (!dragging && Math.hypot(ev.clientX - x0, ev.clientY - y0) < DRAG_THRESHOLD) return;
      pointer.current = { x: ev.clientX, y: ev.clientY };
      if (ghost.current) ghost.current.style.transform = ghostAt(pointer.current);
      const side = sideAt(ev.clientX, ev.clientY);
      if (!dragging || side !== over) {
        dragging = true;
        over = side;
        setDrag({ key: item.key, over });
      }
    };
    const end = (ev: PointerEvent) => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", end);
      window.removeEventListener("pointercancel", end);
      if (!dragging) return;
      const side = ev.type === "pointerup" ? sideAt(ev.clientX, ev.clientY) : undefined;
      // Back onto its own side is no move: keep whatever orientation was set.
      if (side && side !== item.placement.side) moveTo(item, side);
      setDrag(null);
      justDragged.current = true;
      setTimeout(() => (justDragged.current = false), 0);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", end);
    window.addEventListener("pointercancel", end);
  };

  // Checked against the list, which a model or layout change during the drag
  // could shorten.
  const dragged = drag && placed.find((p) => p.key === drag.key);

  return (
    <Card className="mb-3.5 p-4">
      <SectionHeading
        action={
          <div className="flex items-center gap-2">
            <InfoTip>
              Drag a light to the side of the screen it sits on. Click it to pick its device;
              right-click it, or use ⋮, for its settings.
            </InfoTip>
            <AddDevice
              addedIps={devices.map((d) => d.ip)}
              discovery={discovery}
              onAdd={onAdd}
              onRescan={onRescan}
            />
          </div>
        }
      >
        Your setup
      </SectionHeading>
      <div className="grid grid-cols-[minmax(5.5rem,auto)_11rem_minmax(5.5rem,auto)] justify-center gap-1.5">
        {/* The monitor: a screen in the theme's own accent, so it changes with
            the theme, showing the logo like a wallpaper, on a neck and foot so
            it reads as a monitor. */}
        <div aria-hidden className="col-start-2 row-start-2 flex flex-col items-center">
          <div className="grid h-[6.2rem] w-full place-items-center rounded-md border-2 border-border bg-linear-to-br from-accent via-accent/70 to-accent/40">
            <img alt="" className="h-10 w-auto opacity-20" draggable={false} src={logoUrl} />
          </div>
          <div className="h-3 w-5 bg-border" />
          <div className="h-1.5 w-16 rounded-full bg-border" />
        </div>
        {SLOTS.map(({ side, area }) => {
          const here = placed.filter((p) => p.placement.side === side);
          // An empty slot above or below stays small but never changes size:
          // growing it when a drag starts would shift the card under the cursor.
          const empty = isHorizontal(side) && here.length === 0;
          return (
            <div
              className={cx(
                // Wraps above and below, where the slot is only as wide as the
                // screen; the side slots grow outwards instead.
                "flex flex-wrap items-center justify-center gap-1 rounded-lg border-[1.5px] border-dashed border-transparent transition-colors",
                empty ? "h-8" : "min-h-12",
                area,
                drag !== null && "border-border",
                drag?.over === side && "border-accent bg-accent/10",
              )}
              data-side={side}
              key={side}
            >
              {here.map((item) => {
                const { device, product, piece, index, placement } = item;
                const own = setup.find((s) => s.device.ip === device.ip)!;
                const isOn = powers[device.ip] !== false;
                const deviceName = device.name || product?.name || device.model;
                const openMenu = () => {
                  onSelect(device.ip);
                  setOpenKey(item.key);
                };
                return (
                  <PlacedPiece
                    isDragged={drag?.key === item.key}
                    isOpen={openKey === item.key}
                    isSelected={markSelected && device.ip === selectedIp}
                    key={item.key}
                    label={`${deviceName}: ${piece.name}`}
                    menuPlacement={MENU_PLACEMENT[side]}
                    model={device.model}
                    piece={piece}
                    placement={placement}
                    product={product}
                    tag={
                      <span className="flex items-center gap-0.5">
                        <ModeLabel device={device} isOn={isOn} />
                        <MenuButton
                          isOpen={openKey === item.key}
                          label={`${deviceName}: ${piece.name} menu`}
                          onPress={openMenu}
                        />
                      </span>
                    }
                    onClick={() => !justDragged.current && onSelect(device.ip)}
                    onContextMenu={openMenu}
                    onClose={() => setOpenKey((cur) => (cur === item.key ? null : cur))}
                    onPointerDown={(e) => startPress(item, e)}
                  >
                    <PieceMenu
                      isLastOn={
                        own.pieces.filter((p, j) => p.canSwitch && !own.placements[j].off)
                          .length <= 1
                      }
                      piece={piece}
                      placement={placement}
                      subtitle={subtitleOf(device, product)}
                      onBlink={() => blinkPiece(device.ip, device.model, device.layout, index)}
                      onChange={(patch) => edit(device.ip, index, patch)}
                      onSide={(s) => moveTo(item, s)}
                    >
                      <DeviceActions
                        device={device}
                        // With one piece, the piece's own Blink already
                        // blinks the whole device.
                        hasBlink={own.pieces.length !== 1}
                        productName={product?.name}
                        onBlink={() => blinkDevice(device.ip, device.model, device.layout)}
                        onChangeAddress={(to) => onChangeAddress(device.ip, to)}
                        onRemove={() => {
                          setOpenKey(null);
                          onRemove(device.ip);
                        }}
                        onRename={(name) => onRename(device.ip, name)}
                      />
                    </PieceMenu>
                  </PlacedPiece>
                );
              })}
            </div>
          );
        })}
      </div>

      {/* The piece follows the pointer while it's dragged. */}
      {dragged && (
        <div
          className="pointer-events-none fixed top-0 left-0 z-50 opacity-90"
          ref={ghost}
          style={{ transform: ghostAt(pointer.current) }}
        >
          <PieceFace
            model={dragged.device.model}
            piece={dragged.piece}
            placement={dragged.placement}
            product={dragged.product}
          />
        </div>
      )}
    </Card>
  );
}

/** A device's mode in a word, with the playing dot while it plays; dimmed
 *  while the device is switched off. */
function ModeLabel({ device, isOn }: { device: DeviceSettings; isOn: boolean }) {
  return (
    <span
      className={cx(
        "flex max-w-24 items-center gap-1 text-[0.6875rem] font-medium text-foreground transition-opacity",
        !isOn && "opacity-50",
      )}
    >
      <span className="truncate">{modeLabel(device)}</span>
      {device.mode !== "off" && isOn && <PlayingDot />}
    </span>
  );
}

// A piece's picture with its name under it.
function PieceFace({
  model,
  product,
  piece,
  placement,
}: {
  model: string;
  product: Product | undefined;
  piece: PieceInfo;
  placement: Placement;
}) {
  return (
    <span className="flex flex-col items-center gap-1.5">
      <PiecePicture model={model} piece={piece} placement={placement} product={product} />
      <span className="text-[0.6875rem] whitespace-nowrap text-muted">{piece.name}</span>
    </span>
  );
}

/** A menu's contents, scrolling inside the popover's box. React Aria clamps
 *  the popover (the outer element) to the room the window has, writing its
 *  max-height inline; the dialog takes that same limit and scrolls, so a long
 *  menu (the address form open) never spills past the box or off the window. */
const MenuDialog = ({ children }: { children: ReactNode }) => (
  <Popover.Dialog className="max-h-[inherit] overflow-y-auto p-3">{children}</Popover.Dialog>
);

/** The ⋮ that opens a menu from the drawing: small, to fit beside a label,
 *  and a real button, so the menu can be reached without a mouse. */
function MenuButton({
  label,
  isOpen,
  onPress,
}: {
  label: string;
  isOpen: boolean;
  onPress: () => void;
}) {
  return (
    <button
      aria-expanded={isOpen}
      aria-haspopup="dialog"
      aria-label={label}
      className="grid size-5 shrink-0 place-items-center rounded text-muted outline-none transition-colors hover:bg-default hover:text-foreground focus-visible:ring-2 focus-visible:ring-accent"
      type="button"
      onClick={onPress}
    >
      <DotsThreeVerticalIcon weight="bold" />
    </button>
  );
}

// A placed piece: a button that picks its device and the handle a drag starts
// from, with what sits under it (tag) and its menu, which opens beside the
// whole spot. The selected device's pieces wear the accent ring selected
// controls wear elsewhere.
function PlacedPiece({
  label,
  menuPlacement,
  model,
  product,
  piece,
  placement,
  tag,
  isDragged,
  isSelected,
  isOpen,
  onClick,
  onContextMenu,
  onClose,
  onPointerDown,
  children,
}: {
  label: string;
  menuPlacement: (typeof MENU_PLACEMENT)[Side];
  model: string;
  product: Product | undefined;
  piece: PieceInfo;
  placement: Placement;
  tag: ReactNode;
  isDragged: boolean;
  isSelected: boolean;
  isOpen: boolean;
  onClick: () => void;
  onContextMenu: () => void;
  onClose: () => void;
  onPointerDown: (e: React.PointerEvent) => void;
  children: ReactNode;
}) {
  const spot = useRef<HTMLDivElement>(null);
  return (
    <div className="flex flex-col items-center gap-0.5" ref={spot}>
      <button
        aria-label={label}
        aria-pressed={isSelected}
        className={cx(
          "cursor-grab touch-none rounded-lg px-1.5 py-1 outline-none select-none transition-colors hover:bg-default focus-visible:ring-2 focus-visible:ring-accent",
          isSelected && "bg-accent/10 ring-1 ring-accent",
          isDragged && "opacity-40",
        )}
        type="button"
        onClick={onClick}
        onContextMenu={(e) => {
          e.preventDefault();
          onContextMenu();
        }}
        onPointerDown={onPointerDown}
      >
        <PieceFace model={model} piece={piece} placement={placement} product={product} />
      </button>
      {tag}
      <Popover isOpen={isOpen} onOpenChange={(open) => !open && onClose()}>
        <Popover.Content placement={menuPlacement} triggerRef={spot}>
          <Popover.Arrow />
          <MenuDialog>{children}</MenuDialog>
        </Popover.Content>
      </Popover>
    </div>
  );
}
