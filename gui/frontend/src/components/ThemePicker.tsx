import { useState, type ReactNode } from "react";
import { DiscIcon, DropIcon } from "@phosphor-icons/react";
import { DEFAULT_GRADIENT, type Theme } from "../config";
import { AddButton, RemoveButton, SubHead, cx } from "./ui";

// Theme presets, each with a CSS gradient for the swatch preview. "album" has no
// fixed colours (it follows the cover art), so it shows an icon instead.
const PRESETS: { key: string; name: string; css?: string; Icon?: typeof DiscIcon }[] = [
  { key: "vu", name: "VU", css: "linear-gradient(160deg,#22c55e,#eab308,#ef4444)" },
  { key: "fire", name: "Fire", css: "linear-gradient(160deg,#ef4444,#f97316,#fde047)" },
  { key: "ocean", name: "Ocean", css: "linear-gradient(160deg,#22d3ee,#3b82f6,#1e3a8a)" },
  { key: "rainbow", name: "Rainbow", css: "linear-gradient(160deg,#ff0000,#ffff00,#00ff00,#00ffff,#0000ff,#ff00ff)" },
  { key: "nebula", name: "Nebula", css: "linear-gradient(160deg,#10b981,#22d3ee,#8b5cf6,#f472b6)" },
  { key: "dusk", name: "Dusk", css: "linear-gradient(160deg,#7e2268,#ec4899,#f97316,#fde047)" },
  { key: "vapor", name: "Vapor", css: "linear-gradient(160deg,#ec4899,#22d3ee,#a855f7,#f97316)" },
  { key: "gem", name: "Gem", css: "linear-gradient(160deg,#059669,#2563eb,#9333ea,#e11d48)" },
  { key: "white", name: "White", css: "linear-gradient(160deg,#ffffff,#ffffff)" },
  { key: "album", name: "Album", Icon: DiscIcon },
];

/** A theme with stops is a custom gradient; otherwise it's a named preset. */
const isCustom = (theme: Theme) => !!theme.gradient?.length;

export function ThemePicker({
  theme,
  onChange,
}: {
  theme: Theme;
  onChange: (theme: Theme) => void;
}) {
  const custom = isCustom(theme);
  const selected = custom ? "custom" : theme.preset || "vu";
  // Stops survive a trip through the presets: picking one drops the gradient
  // from the config, so the last edited set is remembered here to come back to.
  const [lastStops, setLastStops] = useState(theme.gradient?.length ? theme.gradient : DEFAULT_GRADIENT);
  const stops = theme.gradient?.length ? theme.gradient : lastStops;

  const setStops = (next: string[]) => {
    setLastStops(next);
    onChange({ gradient: next });
  };

  return (
    <>
      <SubHead>Theme</SubHead>
      <div className="swatches">
        {PRESETS.map(({ key, name, css, Icon }) => (
          <Swatch
            key={key}
            name={name}
            css={css}
            icon={Icon && <Icon />}
            selected={selected === key}
            onClick={() => onChange({ preset: key })}
          />
        ))}
        <Swatch
          name="Custom"
          icon={<DropIcon />}
          selected={custom}
          onClick={() => setStops(stops)}
        />
      </div>

      {custom && (
        <>
          <SubHead>Gradient</SubHead>
          <div className="gradient-preview" style={{ background: preview(stops) }} />
          <div className="stops">
            {stops.map((hex, i) => (
              <div className="stoprow" key={i}>
                <input
                  type="color"
                  value={normalizeHex(hex)}
                  onChange={(e) => setStops(stops.map((s, j) => (j === i ? e.target.value : s)))}
                />
                {stops.length > 1 && (
                  <RemoveButton
                    label={`Remove stop ${i + 1}`}
                    onClick={() => setStops(stops.filter((_, j) => j !== i))}
                  />
                )}
              </div>
            ))}
          </div>
          <AddButton onClick={() => setStops([...stops, "#ffffff"])}>stop</AddButton>
        </>
      )}
    </>
  );
}

function Swatch({
  name,
  css,
  icon,
  selected,
  onClick,
}: {
  name: string;
  css?: string;
  icon?: ReactNode;
  selected: boolean;
  onClick: () => void;
}) {
  return (
    <div className={cx("swatch", selected && "sel")} onClick={onClick}>
      <div className={cx("dot", !!icon && "custom")} style={css ? { backgroundImage: css } : undefined}>
        {icon}
      </div>
      <div className="name">{name}</div>
    </div>
  );
}

// A single stop still needs two colours to be a gradient.
const preview = (stops: string[]) =>
  `linear-gradient(90deg, ${(stops.length === 1 ? [stops[0], stops[0]] : stops).join(",")})`;

const normalizeHex = (hex: string) => (hex.startsWith("#") ? hex : `#${hex}`);
