import { Chip, ToggleButton } from "@heroui/react";
import { useState } from "react";
import { type DIYConfig, type DIYStyle, MAX_COLORS } from "../config";
import { ColorList } from "./ColorInput";
import { Hint, SectionHeading, SliderRow, SwitchRow } from "./ui";

// A DIY effect: a style animating your colors, or a combo of up to four
// styles played one after another, in the order picked.

const MAX_STYLES = 4;

export function DIYPanel({
  diy,
  styles,
  onChange,
}: {
  diy: DIYConfig;
  styles: DIYStyle[];
  onChange: (patch: Partial<DIYConfig>) => void;
}) {
  // One style by default; a combo plays several in the order they're picked.
  const [combo, setCombo] = useState(diy.effects.length > 1);
  const toggle = (name: string) => {
    if (!combo) {
      onChange({ effects: [name] });
      return;
    }
    const picked = diy.effects.includes(name);
    if (picked && diy.effects.length === 1) return; // always at least one
    onChange({ effects: picked ? diy.effects.filter((e) => e !== name) : [...diy.effects, name] });
  };
  const full = combo && diy.effects.length >= MAX_STYLES;

  return (
    <div className="flex flex-col gap-1">
      <SwitchRow
        checked={combo}
        label="Combo"
        onChange={(on) => {
          setCombo(on);
          // Back to one style: keep the first.
          if (!on && diy.effects.length > 1) onChange({ effects: diy.effects.slice(0, 1) });
        }}
      />
      <div className="grid grid-cols-3 gap-1.5" role="group" aria-label="DIY styles">
        {styles.map((s) => {
          const order = diy.effects.indexOf(s.name);
          return (
            <ToggleButton
              className="relative w-full text-xs"
              isDisabled={order < 0 && full}
              isSelected={order >= 0}
              key={s.name}
              size="sm"
              onChange={() => toggle(s.name)}
            >
              {s.label}
              {combo && order >= 0 && (
                <Chip className="absolute top-0.5 right-0.5 min-w-4 px-1" size="sm">
                  {order + 1}
                </Chip>
              )}
            </ToggleButton>
          );
        })}
      </div>
      {combo && (
        <Hint>
          Pick up to four; they play in the order picked. Click one again to take it out.
        </Hint>
      )}

      <SliderRow
        label="Speed"
        max={100}
        min={0}
        step={1}
        value={diy.speed}
        onChange={(speed) => onChange({ speed })}
      />
      <SectionHeading>Colors</SectionHeading>
      <ColorList colors={diy.colors} max={MAX_COLORS} onChange={(colors) => onChange({ colors })} />
    </div>
  );
}
