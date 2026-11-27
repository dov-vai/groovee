import { useState, type ReactNode } from "react";
import { DiscIcon, DropIcon } from "@phosphor-icons/react";
import { DEFAULT_GRADIENT, type Theme } from "../config";
import { PRESETS, gradientCss } from "../themes";
import { ColorInput } from "./ColorInput";
import { AddButton, Hint, RemoveButton, SectionHeading, cx } from "./ui";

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
  const [lastStops, setLastStops] = useState(
    theme.gradient?.length ? theme.gradient : DEFAULT_GRADIENT,
  );
  const stops = theme.gradient?.length ? theme.gradient : lastStops;

  const setStops = (next: string[]) => {
    setLastStops(next);
    onChange({ gradient: next });
  };

  return (
    <>
      <SectionHeading>Colours</SectionHeading>
      <div className="flex flex-wrap gap-2.5">
        {PRESETS.map(({ key, name, stops: presetStops }) => (
          <Swatch
            key={key}
            css={presetStops ? gradientCss(presetStops, "160deg") : undefined}
            icon={presetStops ? undefined : <DiscIcon size="1.2em" />}
            name={name}
            selected={selected === key}
            onClick={() => onChange({ preset: key })}
          />
        ))}
        <Swatch
          icon={<DropIcon size="1.2em" />}
          name="Custom"
          selected={custom}
          onClick={() => setStops(stops)}
        />
      </div>
      {selected === "album" && <Hint>Follows the cover art of whatever is playing.</Hint>}

      {custom && (
        <>
          <SectionHeading>Gradient</SectionHeading>
          <div
            className="h-5 rounded-md border border-border"
            style={{ background: gradientCss(stops) }}
          />
          <div className="mt-2.5 flex flex-wrap items-center gap-2">
            {stops.map((hex, i) => (
              <div className="flex items-center gap-0.5" key={i}>
                <ColorInput
                  label={`Stop ${i + 1}`}
                  value={hex}
                  onChange={(c) => setStops(stops.map((s, j) => (j === i ? c : s)))}
                />
                {stops.length > 1 && (
                  <RemoveButton
                    label={`Remove stop ${i + 1}`}
                    onPress={() => setStops(stops.filter((_, j) => j !== i))}
                  />
                )}
              </div>
            ))}
          </div>
          <AddButton onPress={() => setStops([...stops, "#ffffff"])}>Add stop</AddButton>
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
    <button
      aria-pressed={selected}
      className="flex w-12 cursor-pointer flex-col items-center gap-1.5 rounded-md outline-none focus-visible:ring-2 focus-visible:ring-focus focus-visible:ring-offset-2 focus-visible:ring-offset-surface"
      type="button"
      onClick={onClick}
    >
      {/* The selection ring stays neutral: these swatches are already every
          colour there is, so an accent-coloured ring would vanish on half. */}
      <span
        className={cx(
          "flex size-10 items-center justify-center rounded-full border-2 transition-colors",
          selected ? "border-foreground" : "border-border",
          !!icon && "bg-surface-secondary text-muted",
        )}
        style={css ? { backgroundImage: css } : undefined}
      >
        {icon}
      </span>
      <span className={cx("text-[0.6875rem]", selected ? "text-foreground" : "text-muted")}>
        {name}
      </span>
    </button>
  );
}
