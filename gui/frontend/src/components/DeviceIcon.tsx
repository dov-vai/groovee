import { useEffect, useState } from "react";
import {
  ColumnsIcon,
  GridNineIcon,
  LampIcon,
  LightbulbIcon,
  SquaresFourIcon,
  WaveSineIcon,
  type Icon,
} from "@phosphor-icons/react";
import { deviceImage, loadedDeviceImage, loadProducts, productFor, type Product } from "../api";

// What a device looks like in the UI: Govee's own picture of it when the model
// is in the catalog and the picture could be loaded, otherwise an icon for its
// kind, otherwise a bulb.

const KIND_ICONS: Record<string, Icon> = {
  lightBars: ColumnsIcon,
  tableLamp: LampIcon,
  floorLamp: LampIcon,
  strip: WaveSineIcon,
  curtain: GridNineIcon,
  panels: SquaresFourIcon,
};

/** The catalog entry for a model, once the catalog has loaded. */
export function useProduct(model: string): Product | undefined {
  const [product, setProduct] = useState<Product>();
  useEffect(() => {
    let live = true;
    setProduct(undefined);
    if (model) void loadProducts().then((all) => live && setProduct(productFor(all, model)));
    return () => {
      live = false;
    };
  }, [model]);
  return product;
}

/** The device picture as a data URL once loaded; "" until then, or for none. */
export function useDeviceImage(model: string, known: boolean): string {
  // Start from an already-loaded picture: a drag preview is snapshotted as
  // soon as it renders, before any effect could fill it in.
  const [src, setSrc] = useState(() => (known ? loadedDeviceImage(model) : ""));
  useEffect(() => {
    let live = true;
    setSrc(known ? loadedDeviceImage(model) : "");
    if (known) void deviceImage(model).then((img) => live && setSrc(img));
    return () => {
      live = false;
    };
  }, [model, known]);
  return src;
}

const SIZES = {
  // Sized to the line of text beside it, for buttons.
  sm: { tile: "size-5 rounded", icon: "1.1em" },
  // A list row's leading visual, beside a two-line label.
  md: { tile: "size-9 rounded-md", icon: "1.25em" },
};

export function DeviceIcon({
  model,
  product,
  size = "md",
  className = "",
}: {
  model: string;
  product: Product | undefined;
  size?: keyof typeof SIZES;
  className?: string;
}) {
  const src = useDeviceImage(model, !!product);
  const s = SIZES[size];

  if (src) {
    // Govee's pictures are transparent but drawn for a light background: the
    // bars have black outlines that vanish on a dark theme. A faint light halo
    // keeps those edges readable there and is invisible on a light theme.
    return (
      <span className={`grid shrink-0 place-items-center ${s.tile} ${className}`}>
        <img
          alt=""
          className="size-full object-contain drop-shadow-[0_0_1px_rgb(255_255_255/0.55)]"
          src={src}
        />
      </span>
    );
  }

  const Fallback = (product && KIND_ICONS[product.kind]) || LightbulbIcon;
  return (
    <span className={`grid shrink-0 place-items-center ${s.tile} ${className}`}>
      <Fallback size={s.icon} />
    </span>
  );
}
