import type { Product } from "../api";
import type { PieceInfo, Placement } from "../config";
import { DeviceIcon, useDeviceImage } from "./DeviceIcon";

// A piece drawn the way it sits: its slice of Govee's device picture (one bar
// of the two-bar picture, or the whole lamp), turned over when upside down and
// turned sideways when lying flat. Without a picture it falls back to the
// device's kind icon.

/** Height of a standing piece, in px. */
const SIZE = 56;

export function PiecePicture({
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
  const src = useDeviceImage(model, !!product);
  const [c0, c1] = piece.crop;
  if (!src || c1 <= c0) {
    return <DeviceIcon className="text-muted" model={model} product={product} />;
  }

  // The crop is a slice of the picture's width; scale the whole picture to
  // SIZE tall and slide it so only that slice shows.
  const width = Math.max(1, Math.round((c1 - c0) * SIZE));
  const turn = placement.lying ? (placement.reversed ? 90 : -90) : placement.reversed ? 180 : 0;
  // Lying flat swaps the box's sides, so the slot lays out the turned shape.
  const box = placement.lying ? { width: SIZE, height: width } : { width, height: SIZE };

  return (
    <span className="relative shrink-0" style={box}>
      {/* Centered absolutely, so the standing-size picture turns inside the
          box instead of pushing the layout before it turns. */}
      <span
        className="absolute top-1/2 left-1/2 overflow-hidden transition-transform duration-200"
        style={{ width, height: SIZE, transform: `translate(-50%, -50%) rotate(${turn}deg)` }}
      >
        {/* Not draggable itself: grabbing the picture must drag the piece,
            not the image file (which is the whole device picture). */}
        <img
          alt=""
          className="pointer-events-none absolute top-0 max-w-none drop-shadow-[0_0_1px_rgb(255_255_255/0.55)]"
          draggable={false}
          src={src}
          style={{ width: SIZE, height: SIZE, left: -c0 * SIZE }}
        />
      </span>
    </span>
  );
}
