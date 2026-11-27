import { ColorArea, ColorPicker, ColorSlider, ColorSwatch, Label } from "@heroui/react";
import { normalizeHex } from "../themes";
import { AddButton, RemoveButton } from "./ui";

// One color as a swatch that opens a picker, and a list of them: the same
// control wherever a color is chosen (theme gradients, music, DIY).

export function ColorInput({
  value,
  label,
  showHex = true,
  onChange,
}: {
  value: string;
  /** Accessible name, e.g. "Color 2". */
  label: string;
  showHex?: boolean;
  onChange: (hex: string) => void;
}) {
  return (
    <ColorPicker value={normalizeHex(value)} onChange={(c) => onChange(c.toString("hex"))}>
      <ColorPicker.Trigger>
        <ColorSwatch className="rounded-md" size="lg" />
        {showHex && <Label className="tabular text-xs text-muted">{normalizeHex(value)}</Label>}
      </ColorPicker.Trigger>
      <ColorPicker.Popover>
        <ColorArea
          aria-label={`${label} colour`}
          className="max-w-full"
          colorSpace="hsb"
          xChannel="saturation"
          yChannel="brightness"
        >
          <ColorArea.Thumb />
        </ColorArea>
        <ColorSlider aria-label={`${label} hue`} channel="hue" className="gap-1 px-1" colorSpace="hsb">
          <ColorSlider.Track>
            <ColorSlider.Thumb />
          </ColorSlider.Track>
        </ColorSlider>
      </ColorPicker.Popover>
    </ColorPicker>
  );
}

/** An editable list of 1 to max colors. */
export function ColorList({
  colors,
  max,
  onChange,
}: {
  colors: string[];
  max: number;
  onChange: (colors: string[]) => void;
}) {
  return (
    <div>
      <div className="flex flex-wrap items-center gap-2">
        {colors.map((hex, i) => (
          <div className="flex items-center gap-0.5" key={i}>
            <ColorInput
              label={`Color ${i + 1}`}
              showHex={false}
              value={hex}
              onChange={(c) => onChange(colors.map((s, j) => (j === i ? c : s)))}
            />
            {colors.length > 1 && (
              <RemoveButton
                label={`Remove color ${i + 1}`}
                onPress={() => onChange(colors.filter((_, j) => j !== i))}
              />
            )}
          </div>
        ))}
      </div>
      {colors.length < max && (
        <div className="mt-2">
          <AddButton onPress={() => onChange([...colors, "#ffffff"])}>Add color</AddButton>
        </div>
      )}
    </div>
  );
}
