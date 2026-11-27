import { useState } from "react";
import { Button, Spinner, ToggleButton, ToggleButtonGroup } from "@heroui/react";
import type { PieceInfo, Placement, Side } from "../config";
import { InfoTip, SwitchRow } from "./ui";

// What opens when you click a piece in the setup card: where it sits, which way
// it's turned, and a way to find it on the real device.

const SIDES: { id: Side; label: string }[] = [
  { id: "left", label: "Left" },
  { id: "above", label: "Above" },
  { id: "below", label: "Below" },
  { id: "right", label: "Right" },
];

export function PieceMenu({
  piece,
  subtitle,
  placement,
  onSide,
  onChange,
  onBlink,
  isLastOn,
}: {
  piece: PieceInfo;
  subtitle: string;
  placement: Placement;
  /** The only piece still on: switching it off is the power switch's job. */
  isLastOn: boolean;
  /** Moving to a side also picks that side's default orientation. */
  onSide: (side: Side) => void;
  onChange: (patch: Partial<Placement>) => void;
  onBlink: () => Promise<void>;
}) {
  const [blinking, setBlinking] = useState(false);
  const [blinkError, setBlinkError] = useState("");
  // A failure is shown here, by the button that caused it, rather than in the
  // window's banner far from where you're looking.
  const blink = async () => {
    setBlinking(true);
    setBlinkError("");
    try {
      await onBlink();
    } catch (e) {
      setBlinkError(`Couldn't blink: ${e}`);
    } finally {
      setBlinking(false);
    }
  };

  return (
    <div className="flex w-64 flex-col gap-1">
      <div>
        <p className="text-sm font-semibold">{piece.name}</p>
        <p className="text-xs text-muted">{subtitle}</p>
      </div>

      {piece.canSwitch && (
        <div className="flex items-center gap-2">
          <div className="min-w-0 flex-1">
            <SwitchRow
              checked={!placement.off}
              disabled={!placement.off && isLastOn}
              label="On"
              onChange={(on) => onChange({ off: !on })}
            />
          </div>
          <InfoTip>
            {!placement.off && isLastOn
              ? "Use the power switch to turn everything off."
              : "Switches just this light off. It stays dark whatever plays, syncing included."}
          </InfoTip>
        </div>
      )}

      <Choice
        label="Side"
        options={SIDES}
        value={placement.side}
        onChange={(side) => onSide(side as Side)}
      />

      {piece.canLie && (
        <>
          <Choice
            label="Orientation"
            options={[
              { id: "standing", label: "Standing" },
              { id: "lying", label: "Lying flat" },
            ]}
            value={placement.lying ? "lying" : "standing"}
            onChange={(o) => onChange({ lying: o === "lying" })}
          />
          {/* The ⓘ sits beside the switch, not in its label, where a click on
              it would flip the switch. */}
          <div className="flex items-center gap-2">
            <div className="min-w-0 flex-1">
              <SwitchRow
                checked={placement.reversed}
                label={placement.lying ? "Reversed" : "Upside down"}
                onChange={(reversed) => onChange({ reversed })}
              />
            </div>
            <InfoTip>
              {placement.lying
                ? "Turn on if the left of the screen shows on the right of this bar."
                : "Turn on if the top of the screen shows at the bottom of this bar."}
            </InfoTip>
          </div>
        </>
      )}

      <Button
        className="mt-2"
        isDisabled={placement.off}
        isPending={blinking}
        size="sm"
        variant="outline"
        onPress={() => void blink()}
      >
        {blinking && <Spinner color="current" size="sm" />}
        Blink this light
      </Button>
      {placement.off && <p className="text-xs text-muted">This light is switched off.</p>}
      {blinkError && <p className="text-xs text-danger">{blinkError}</p>}
    </div>
  );
}

function Choice({
  label,
  options,
  value,
  onChange,
}: {
  label: string;
  options: { id: string; label: string }[];
  value: string;
  onChange: (id: string) => void;
}) {
  return (
    // Label above, buttons sharing the full width: four sides don't fit beside
    // a label in a menu this narrow.
    <div className="flex flex-col gap-1.5 py-1.5 text-sm">
      <span>{label}</span>
      <ToggleButtonGroup
        disallowEmptySelection
        aria-label={label}
        className="w-full"
        selectedKeys={[value]}
        selectionMode="single"
        size="sm"
        onSelectionChange={(keys) => {
          const id = [...keys][0];
          if (id) onChange(String(id));
        }}
      >
        {options.map((o, i) => (
          <ToggleButton className="flex-1" id={o.id} key={o.id}>
            {i > 0 && <ToggleButtonGroup.Separator />}
            {o.label}
          </ToggleButton>
        ))}
      </ToggleButtonGroup>
    </div>
  );
}
