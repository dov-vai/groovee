import { useEffect, useRef, useState } from "react";
import { DragPreview, useDrag } from "react-aria";
import type { DragPreviewRenderer } from "react-aria-components";
import { DropZone } from "react-aria-components";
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

/** Drag payload type: the dragged piece's index. */
const PIECE = "application/x-groovee-piece";

const SLOTS: { side: Side; area: string }[] = [
  { side: "above", area: "col-start-2 row-start-1" },
  { side: "left", area: "col-start-1 row-start-2" },
  { side: "right", area: "col-start-3 row-start-2" },
  { side: "below", area: "col-start-2 row-start-3" },
];

const isHorizontal = (side: Side) => side === "above" || side === "below";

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
  const [dragging, setDragging] = useState(false);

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
            <DropZone
              aria-label={`${side} of the screen`}
              className={({ isDropTarget }) =>
                cx(
                  "flex items-center justify-center gap-1 rounded-lg border-[1.5px] border-dashed border-transparent transition-colors",
                  empty ? "h-8" : "min-h-12",
                  area,
                  dragging && "border-border",
                  isDropTarget && "border-accent bg-accent/10",
                )
              }
              getDropOperation={(types) => (types.has(PIECE) ? "move" : "cancel")}
              key={side}
              onDrop={async (e) => {
                for (const item of e.items) {
                  if (item.kind === "text" && item.types.has(PIECE)) {
                    moveTo(Number(await item.getText(PIECE)), side);
                  }
                }
              }}
            >
              {pieces.map(
                (piece, i) =>
                  placements[i].side === side && (
                    <PieceButton
                      key={i}
                      index={i}
                      model={device.model}
                      piece={piece}
                      placement={placements[i]}
                      product={product}
                      onDragging={setDragging}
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
            </DropZone>
          );
        })}
      </div>
    </Card>
  );
}

// A placed piece: draggable to another side, and a button that opens its menu.
function PieceButton({
  index,
  model,
  product,
  piece,
  placement,
  onDragging,
  children,
}: {
  index: number;
  model: string;
  product: Product | undefined;
  piece: PieceInfo;
  placement: Placement;
  onDragging: (dragging: boolean) => void;
  children: React.ReactNode;
}) {
  // Without a preview of its own the drag image is a snapshot of the page
  // around the piece, which catches a neighbor's label when two pieces share a
  // side. This draws just this piece.
  const preview = useRef<DragPreviewRenderer>(null);
  // hasDragButton keeps Enter and Space for opening the menu; keyboard users
  // move a piece with the menu's Side control instead.
  const { dragProps, isDragging } = useDrag({
    getItems: () => [{ [PIECE]: String(index) }],
    hasDragButton: true,
    preview,
    onDragStart: () => onDragging(true),
    onDragEnd: () => onDragging(false),
  });

  return (
    <Popover>
      <Popover.Trigger
        {...dragProps}
        aria-label={`${piece.name} settings`}
        className={cx(
          "flex cursor-grab flex-col items-center gap-1.5 rounded-lg px-1.5 py-1 outline-none transition-colors hover:bg-default focus-visible:ring-2 focus-visible:ring-accent",
          isDragging && "opacity-40",
        )}
      >
        <PiecePicture model={model} piece={piece} placement={placement} product={product} />
        <span className="text-[0.6875rem] whitespace-nowrap text-muted">{piece.name}</span>
      </Popover.Trigger>
      <DragPreview ref={preview}>
        {() => (
          <div className="flex flex-col items-center gap-1.5 rounded-lg bg-surface px-1.5 py-1">
            <PiecePicture model={model} piece={piece} placement={placement} product={product} />
            <span className="text-[0.6875rem] whitespace-nowrap text-muted">{piece.name}</span>
          </div>
        )}
      </DragPreview>
      <Popover.Content placement="bottom">
        <Popover.Arrow />
        <Popover.Dialog className="p-3">{children}</Popover.Dialog>
      </Popover.Content>
    </Popover>
  );
}
