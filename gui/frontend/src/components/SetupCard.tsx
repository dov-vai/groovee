import { useEffect, useRef, useState, type ReactNode } from "react";
import { Card, Popover } from "@heroui/react";
import { blinkPiece, pieces as fetchPieces, type Product } from "../api";
import {
  resolvePlacements,
  type DeviceConfig,
  type LayoutConfig,
  type PieceInfo,
  type Placement,
  type Side,
} from "../config";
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
  x: number;
  y: number;
  over: Side | undefined;
}

/** The slot under a point, from the data-side attribute on the slots. */
const sideAt = (x: number, y: number) =>
  (document.elementFromPoint(x, y)?.closest("[data-side]")?.getAttribute("data-side") ??
    undefined) as Side | undefined;

export function SetupCard({
  device,
  layout,
  onPlacementChange,
}: {
  device: DeviceConfig;
  layout: LayoutConfig | undefined;
  onPlacementChange: (placement: Placement[]) => void;
}) {
  const product = useProduct(device.model);
  const [pieces, setPieces] = useState<PieceInfo[]>([]);
  const [drag, setDrag] = useState<Drag | null>(null);
  // Set when a drag ends, so the release doesn't also open the piece's menu.
  const justDragged = useRef(false);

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

    const move = (ev: PointerEvent) => {
      if (!dragging && Math.hypot(ev.clientX - x0, ev.clientY - y0) < DRAG_THRESHOLD) return;
      dragging = true;
      setDrag({ index, x: ev.clientX, y: ev.clientY, over: sideAt(ev.clientX, ev.clientY) });
    };
    const end = (ev: PointerEvent) => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", end);
      window.removeEventListener("pointercancel", end);
      if (!dragging) return;
      const side = ev.type === "pointerup" ? sideAt(ev.clientX, ev.clientY) : undefined;
      if (side) moveTo(index, side);
      setDrag(null);
      justDragged.current = true;
      setTimeout(() => (justDragged.current = false), 0);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", end);
    window.addEventListener("pointercancel", end);
  };

  const subtitle = [product?.name, device.model].filter(Boolean).join(" · ");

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
        <div
          aria-hidden
          // Drawn in the theme's own accent, so the screen changes with the theme.
          className="col-start-2 row-start-2 h-[6.2rem] rounded-md border-2 border-border bg-linear-to-br from-accent/45 via-accent/15 to-surface-secondary"
        />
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
                      suppressOpen={() => justDragged.current}
                      onPointerDown={(e) => startPress(i, e)}
                    >
                      <PieceMenu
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
      {drag && (
        <div
          className="pointer-events-none fixed z-50 -translate-x-1/2 -translate-y-1/2 opacity-90"
          style={{ left: drag.x, top: drag.y }}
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
  suppressOpen,
  onPointerDown,
  children,
}: {
  model: string;
  product: Product | undefined;
  piece: PieceInfo;
  placement: Placement;
  isDragged: boolean;
  /** True right after a drag, whose release must not also open the menu. */
  suppressOpen: () => boolean;
  onPointerDown: (e: React.PointerEvent) => void;
  children: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  return (
    <Popover isOpen={open} onOpenChange={(o) => setOpen(o && !suppressOpen())}>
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
