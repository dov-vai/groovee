import { Chip, ToggleButton } from "@heroui/react";
import { useState } from "react";
import { type DIYConfig, type DIYStyle, MAX_COLORS } from "../config";
import { ColorList } from "./ColorInput";
import { Hint, SectionHeading, SliderRow, SwitchRow } from "./ui";

// A DIY effect: a style animating your colors, or, on models that take them
// (the bars), a combo of up to four styles played one after another, in the
// order picked.

const MAX_STYLES = 4;

export function DIYPanel({
  diy,
  styles,
  combos,
  onChange,
}: {
  diy: DIYConfig;
  styles: DIYStyle[];
  /** Whether the device plays combos; the lamp plays one style at a time. */
  combos: boolean;
  onChange: (patch: Partial<DIYConfig>) => void;
}) {
  // The saved styles may be another model's (switching between the bars and
  // the lamp), or a combo this device can't play: show what it does play, and
  // save that with any edit here, so the device gets an effect it has.
  const saved = diy.effects.filter((e) => styles.some((s) => s.name === e));
  const effects = saved.length === 0 ? [styles[0].name] : combos ? saved : saved.slice(0, 1);
  const shown = effects.length === diy.effects.length && effects.every((e, i) => e === diy.effects[i]);
  const change = (patch: Partial<DIYConfig>) => onChange(shown ? patch : { effects, ...patch });

  // One style by default; a combo plays several in the order they're picked.
  const [comboOn, setCombo] = useState(effects.length > 1);
  const combo = combos && comboOn;
  const toggle = (name: string) => {
    if (!combo) {
      change({ effects: [name] });
      return;
    }
    const picked = effects.includes(name);
    if (picked && effects.length === 1) return; // always at least one
    change({ effects: picked ? effects.filter((e) => e !== name) : [...effects, name] });
  };
  const full = combo && effects.length >= MAX_STYLES;

  return (
    <div className="flex flex-col gap-1">
      {combos && (
        <SwitchRow
          checked={combo}
          label="Combo"
          onChange={(on) => {
            setCombo(on);
            // Back to one style: keep the first.
            if (!on && effects.length > 1) change({ effects: effects.slice(0, 1) });
          }}
        />
      )}
      <div className="grid grid-cols-3 gap-1.5" role="group" aria-label="DIY styles">
        {styles.map((s) => {
          const order = effects.indexOf(s.name);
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
        onChange={(speed) => change({ speed })}
      />
      <SectionHeading>Colors</SectionHeading>
      <ColorList colors={diy.colors} max={MAX_COLORS} onChange={(colors) => change({ colors })} />
    </div>
  );
}
