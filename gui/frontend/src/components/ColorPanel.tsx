import { Button, ToggleButton, ToggleButtonGroup } from "@heroui/react";
import { useState } from "react";
import type { ColorConfig, Placement, SegmentColor, Side } from "../config";
import { ColorInput } from "./ColorInput";
import { Hint, Row, SliderRow, SwitchRow, cx } from "./ui";

// A static color the device shows by itself: one for the whole device, or
// one per segment, each with its own brightness.

/** A piece's segments, drawn where it sits. */
export interface ColorPiece {
  label: string;
  /** Segment numbers, bottom to top (left to right when lying). */
  segments: number[];
  placement: Placement;
}

/** Sides in reading order, so the pieces line up the way they stand. */
const SIDE_ORDER: Side[] = ["left", "above", "below", "right"];

export function ColorPanel({
  color,
  segmentCount,
  pieces,
  onChange,
}: {
  color: ColorConfig;
  /** Segments that take a color of their own; 0 = whole device only. */
  segmentCount: number;
  pieces: ColorPiece[];
  onChange: (patch: Partial<ColorConfig>) => void;
}) {
  const perSegment = segmentCount > 0 && color.segments.length === segmentCount;
  // Which segments the controls change; all of them to start with.
  const [picked, setPicked] = useState<Set<number>>(() => new Set(color.segments.keys()));
  const selected = perSegment ? [...picked].filter((i) => i < segmentCount) : [0];
  const shown = color.segments[selected[0] ?? 0] ?? color.segments[0];

  const apply = (change: Partial<SegmentColor>) =>
    onChange({
      segments: color.segments.map((s, i) => (selected.includes(i) ? { ...s, ...change } : s)),
    });

  const setMode = (mode: "whole" | "segments") => {
    const first = color.segments[0];
    // Whole has no brightness of its own (the device's slider is for that), so
    // a per-segment level isn't carried into it unseen.
    const segments =
      mode === "whole"
        ? [{ ...first, brightness: 100 }]
        : Array.from({ length: segmentCount }, () => ({ ...first }));
    setPicked(new Set(segments.keys()));
    onChange({ segments });
  };

  return (
    <div className="flex flex-col gap-1">
      {segmentCount > 0 && (
        <ToggleButtonGroup
          disallowEmptySelection
          fullWidth
          aria-label="Color the whole device or each segment"
          selectedKeys={[perSegment ? "segments" : "whole"]}
          selectionMode="single"
          size="sm"
          onSelectionChange={(keys) => {
            const [k] = keys;
            if (k) setMode(k as "whole" | "segments");
          }}
        >
          <ToggleButton id="whole">Whole</ToggleButton>
          <ToggleButton id="segments">
            <ToggleButtonGroup.Separator />
            Per segment
          </ToggleButton>
        </ToggleButtonGroup>
      )}

      {perSegment && (
        <>
          <Segments
            color={color}
            picked={picked}
            pieces={pieces}
            onToggle={(i) =>
              setPicked((cur) => {
                const next = new Set(cur);
                if (!next.delete(i)) next.add(i);
                return next;
              })
            }
          />
          <div className="flex gap-2">
            <Button size="sm" variant="ghost" onPress={() => setPicked(new Set(color.segments.keys()))}>
              Select all
            </Button>
            <Button size="sm" variant="ghost" onPress={() => setPicked(new Set())}>
              Select none
            </Button>
          </div>
          {selected.length === 0 && <Hint>Click segments above to pick the ones to change.</Hint>}
        </>
      )}

      {selected.length > 0 && (
        <>
          <SwitchRow
            checked={shown.kelvin > 0}
            label="Temperature"
            onChange={(on) => apply({ kelvin: on ? 4000 : 0 })}
          />
          {shown.kelvin > 0 ? (
            <SliderRow
              label="Warm to cool"
              max={9000}
              min={2000}
              step={100}
              unit="K"
              value={shown.kelvin}
              onChange={(kelvin) => apply({ kelvin })}
            />
          ) : (
            <Row label="Color">
              <div>
                <ColorInput label="Color" value={shown.color} onChange={(c) => apply({ color: c, kelvin: 0 })} />
              </div>
            </Row>
          )}
          {perSegment && (
            <SliderRow
              label="Brightness"
              max={100}
              min={1}
              step={1}
              unit="%"
              value={shown.brightness}
              onChange={(brightness) => apply({ brightness })}
            />
          )}
        </>
      )}
    </div>
  );
}

/** The device's segments, one strip per piece, where the pieces sit. */
function Segments({
  color,
  picked,
  pieces,
  onToggle,
}: {
  color: ColorConfig;
  picked: Set<number>;
  pieces: ColorPiece[];
  onToggle: (segment: number) => void;
}) {
  const ordered = [...pieces].sort(
    (a, b) => SIDE_ORDER.indexOf(a.placement.side) - SIDE_ORDER.indexOf(b.placement.side),
  );
  return (
    <div className="flex items-end justify-center gap-6 py-3">
      {ordered.map((p) => {
        const { lying, reversed } = p.placement;
        // Bottom to top as numbered; a piece upside down shows them top down.
        // Drawn top first when standing, so the bottom segment ends at the bottom.
        let segs = reversed ? [...p.segments].reverse() : p.segments;
        if (!lying) segs = [...segs].reverse();
        return (
          <div className="flex flex-col items-center gap-1.5" key={p.label}>
            {/* Rings stand 4 px off each square: a 12 px gap keeps neighbours apart. */}
            <div className={cx("flex gap-3", lying ? "flex-row" : "flex-col")}>
              {segs.map((i) => {
                const s = color.segments[i];
                const on = picked.has(i);
                // The segment's own color fills the square, so selection shows
                // beside it (a dot) and around it (a ring standing off it).
                return (
                  <button
                    aria-label={`${p.label}, segment ${p.segments.indexOf(i) + 1}`}
                    aria-pressed={on}
                    className={cx("flex items-center gap-1.5", dotSide(p.placement))}
                    key={i}
                    type="button"
                    onClick={() => onToggle(i)}
                  >
                    <span
                      className={cx("size-1.5 rounded-full transition-colors", on ? "bg-accent" : "bg-border")}
                    />
                    <span
                      className={cx(
                        "size-7 rounded-md border border-border transition",
                        on && "ring-2 ring-accent ring-offset-2 ring-offset-surface",
                      )}
                      style={{ background: segmentCss(s), opacity: 0.35 + (0.65 * (s?.brightness ?? 100)) / 100 }}
                    />
                  </button>
                );
              })}
            </div>
            <span className="text-xs text-muted">{p.label}</span>
          </div>
        );
      })}
    </div>
  );
}

/** Puts a segment's selection dot on the piece's outer side, mirroring how
 *  the pieces sit: left of a bar on the left, right of one on the right,
 *  above or below a bar lying above or below the screen. */
function dotSide({ side, lying }: Placement): string {
  if (lying) return side === "below" ? "flex-col-reverse" : "flex-col";
  return side === "right" ? "flex-row-reverse" : "flex-row";
}

/** A segment's color as CSS: its color, or its white temperature. */
function segmentCss(s: SegmentColor | undefined): string {
  if (!s) return "transparent";
  if (s.kelvin <= 0) return s.color;
  // Tanner Helland's approximation, as internal/govee KelvinToRGB.
  const t = s.kelvin / 100;
  const clamp = (v: number) => Math.round(Math.min(255, Math.max(0, v)));
  const r = t <= 66 ? 255 : clamp(329.698727446 * (t - 60) ** -0.1332047592);
  const g = t <= 66 ? clamp(99.4708025861 * Math.log(t) - 161.1195681661) : clamp(288.1221695283 * (t - 60) ** -0.0755148492);
  const b = t >= 66 ? 255 : t <= 19 ? 0 : clamp(138.5177312231 * Math.log(t - 10) - 305.0447927307);
  return `rgb(${r} ${g} ${b})`;
}
