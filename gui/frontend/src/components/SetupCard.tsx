import { useEffect, useRef, useState, type ReactNode } from "react";
import { Card, Popover } from "@heroui/react";
import { blinkPiece, pieces as fetchPieces, type Product } from "../api";
import {
  resolvePlacements,
  type DeviceSettings,
  type LayoutConfig,
  type PieceInfo,
  type Placement,
  type Side,
} from "../config";
// The tray's white silhouette of the logo, the same file the daemon embeds.
import logoUrl from "../../../../assets/tray.png";
import { useProduct } from "./DeviceIcon";
import { PieceMenu } from "./PieceMenu";
import { PiecePicture } from "./PiecePicture";
import { InfoTip, SectionHeading, cx } from "./ui";

// Where the lights are: a small drawing of the screen with each piece of the
// device on the side it physically sits. Drag a piece to another side, or click
// it for its settings. Video samples the screen by this; reversing a piece
// also turns its audio fill around.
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

/** How far the pointer moves before a press on a piece becomes a drag, in px. */
const DRAG_THRESHOLD = 5;

const isHorizontal = (side: Side) => side === "above" || side === "below";

interface Drag {
  index: number;
  over: Side | undefined;
}

/** Centers the floating piece on the pointer. */
const ghostAt = ({ x, y }: { x: number; y: number }) =>
  `translate(${x}px, ${y}px) translate(-50%, -50%)`;

/** The slot under a point, from the data-side attribute on the slots. */
const sideAt = (x: number, y: number) =>
  (document.elementFromPoint(x, y)?.closest("[data-side]")?.getAttribute("data-side") ??
    undefined) as Side | undefined;

export function SetupCard({
  device,
  layout,
  onPlacementChange,
}: {
  device: DeviceSettings;
  layout: LayoutConfig | undefined;
  onPlacementChange: (placement: Placement[]) => void;
}) {
  const product = useProduct(device.model);
  const [pieces, setPieces] = useState<PieceInfo[]>([]);
  const [drag, setDrag] = useState<Drag | null>(null);
  // The floating piece is moved straight through the DOM: redrawing the card on
  // every pointer move made dragging choppy. React only hears about the drag
  // starting, the slot under the pointer changing, and the drop.
  const ghost = useRef<HTMLDivElement>(null);
  const pointer = useRef({ x: 0, y: 0 });
  // Set when a drag ends, so the release doesn't also open the piece's menu.
  const justDragged = useRef(false);
  // Which piece's menu is open. It lives here, not in the piece, because
  // choosing another Side moves the piece into another slot, which rebuilds it:
  // a menu kept inside the piece would close and drop keyboard focus.
  const [openIndex, setOpenIndex] = useState<number | null>(null);

  // The pieces follow the model and the layout override as edited.
  const layoutKey = JSON.stringify(layout ?? null);
  useEffect(() => {
    let live = true;
    void fetchPieces(device.model, layout).then((p) => live && setPieces(p));
    return () => {
      live = false;
    };
    // layoutKey stands in for layout: a new object with the same contents
    // shouldn't refetch.
  }, [device.model, layoutKey]);

  const placements = resolvePlacements(pieces, device.placement);
  // Every edit writes every piece's placement, so what's saved is what's shown.
  const edit = (i: number, patch: Partial<Placement>) =>
    onPlacementChange(placements.map((p, j) => (j === i ? { ...p, ...patch } : p)));
  // Moving to a side lays a piece flat above or below the screen when it can,
  // and stands it up at the sides; the menu can override that afterwards.
  const moveTo = (i: number, side: Side) =>
    edit(i, { side, lying: pieces[i].canLie && isHorizontal(side) });

  // A press on a piece becomes a drag once the pointer has moved a little;
  // until then it's a click, which opens the piece's menu.
  const startPress = (index: number, e: React.PointerEvent) => {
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
        setDrag({ index, over });
      }
    };
    const end = (ev: PointerEvent) => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", end);
      window.removeEventListener("pointercancel", end);
      if (!dragging) return;
      const side = ev.type === "pointerup" ? sideAt(ev.clientX, ev.clientY) : undefined;
      // Back onto its own side is no move: keep whatever orientation was set.
      if (side && side !== placements[index].side) moveTo(index, side);
      setDrag(null);
      justDragged.current = true;
      setTimeout(() => (justDragged.current = false), 0);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", end);
    window.addEventListener("pointercancel", end);
  };

  const subtitle = product ? `${product.name} (${device.model})` : device.model;

  return (
    <Card className="mb-3.5 p-4">
      <SectionHeading
        action={
          <InfoTip>Drag a light to the side of the screen it sits on. Click it for its settings.</InfoTip>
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
          // An empty slot above or below stays small but never changes size:
          // growing it when a drag starts would shift the card under the cursor.
          const empty = isHorizontal(side) && !placements.some((p) => p.side === side);
          return (
            <div
              className={cx(
                "flex items-center justify-center gap-1 rounded-lg border-[1.5px] border-dashed border-transparent transition-colors",
                empty ? "h-8" : "min-h-12",
                area,
                drag !== null && "border-border",
                drag?.over === side && "border-accent bg-accent/10",
              )}
              data-side={side}
              key={side}
            >
              {pieces.map(
                (piece, i) =>
                  placements[i].side === side && (
                    <PieceButton
                      isDragged={drag?.index === i}
                      key={i}
                      model={device.model}
                      piece={piece}
                      placement={placements[i]}
                      product={product}
                      isOpen={openIndex === i}
                      onOpenChange={(open) => {
                        if (open && justDragged.current) return;
                        setOpenIndex((cur) => (open ? i : cur === i ? null : cur));
                      }}
                      onPointerDown={(e) => startPress(i, e)}
                    >
                      <PieceMenu
                        isLastOn={
                          pieces.filter((p, j) => p.canSwitch && !placements[j].off).length <= 1
                        }
                        piece={piece}
                        placement={placements[i]}
                        subtitle={subtitle}
                        onBlink={() => blinkPiece(device.ip, device.model, layout, i)}
                        onChange={(patch) => edit(i, patch)}
                        onSide={(s) => moveTo(i, s)}
                      />
                    </PieceButton>
                  ),
              )}
            </div>
          );
        })}
      </div>

      {/* The piece follows the pointer while it's dragged. */}
      {/* Checked against the lists, which a model or layout change during
          the drag could shorten. */}
      {drag && pieces[drag.index] && placements[drag.index] && (
        <div
          className="pointer-events-none fixed top-0 left-0 z-50 opacity-90"
          ref={ghost}
          style={{ transform: ghostAt(pointer.current) }}
        >
          <PieceFace
            model={device.model}
            piece={pieces[drag.index]}
            placement={placements[drag.index]}
            product={product}
          />
        </div>
      )}
    </Card>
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

// A placed piece: a button that opens its menu, and the handle a drag starts
// from.
function PieceButton({
  model,
  product,
  piece,
  placement,
  isDragged,
  isOpen,
  onOpenChange,
  onPointerDown,
  children,
}: {
  model: string;
  product: Product | undefined;
  piece: PieceInfo;
  placement: Placement;
  isDragged: boolean;
  isOpen: boolean;
  onOpenChange: (open: boolean) => void;
  onPointerDown: (e: React.PointerEvent) => void;
  children: ReactNode;
}) {
  return (
    <Popover isOpen={isOpen} onOpenChange={onOpenChange}>
      <Popover.Trigger
        aria-label={`${piece.name} settings`}
        className={cx(
          "cursor-grab touch-none rounded-lg px-1.5 py-1 outline-none select-none transition-colors hover:bg-default focus-visible:ring-2 focus-visible:ring-accent",
          isDragged && "opacity-40",
        )}
        onPointerDown={onPointerDown}
      >
        <PieceFace model={model} piece={piece} placement={placement} product={product} />
      </Popover.Trigger>
      <Popover.Content placement="bottom">
        <Popover.Arrow />
        <Popover.Dialog className="p-3">{children}</Popover.Dialog>
      </Popover.Content>
    </Popover>
  );
}
