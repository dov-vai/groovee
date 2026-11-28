import { useId, type ReactNode } from "react";
import { Button, Separator, Spinner, Switch, ToggleButton, ToggleButtonGroup } from "@heroui/react";
import type { PieceInfo, Placement, Side } from "../config";
import { useBlink } from "../hooks/useBlink";
import { InfoTip, cx } from "./ui";

// What opens when you click a piece in the setup card: where it sits, which way
// it's turned, and a way to find it on the real device. Below a divider come
// the actions of the device the piece belongs to (children).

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
  children,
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
  /** The device's own actions, in their own section. */
  children?: ReactNode;
}) {
  const blink = useBlink(onBlink);

  return (
    <div className="flex w-64 flex-col gap-1">
      <div>
        <p className="text-sm font-semibold">{piece.name}</p>
        <p className="text-xs text-muted">{subtitle}</p>
      </div>

      {piece.canSwitch && (
        <MenuSwitch
          checked={!placement.off}
          disabled={!placement.off && isLastOn}
          info={
            !placement.off && isLastOn
              ? "Use the power switch to turn everything off."
              : "Switches just this light off. It stays dark whatever plays, syncing included."
          }
          label="On"
          onChange={(on) => onChange({ off: !on })}
        />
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
          <MenuSwitch
            checked={placement.reversed}
            info={
              placement.lying
                ? "Turn on if the left of the screen shows on the right of this bar."
                : "Turn on if the top of the screen shows at the bottom of this bar."
            }
            label={placement.lying ? "Reversed" : "Upside down"}
            onChange={(reversed) => onChange({ reversed })}
          />
        </>
      )}

      <Button
        className="mt-2"
        isDisabled={placement.off}
        isPending={blink.blinking}
        size="sm"
        variant="outline"
        onPress={blink.run}
      >
        {blink.blinking && <Spinner color="current" size="sm" />}
        Blink this light
      </Button>
      {placement.off && <p className="text-xs text-muted">This light is switched off.</p>}
      {blink.error && <p className="text-xs text-danger">{blink.error}</p>}

      {children && (
        <>
          <Separator className="my-2" />
          {children}
        </>
      )}
    </div>
  );
}

/** A switch row of the menu: its label with the ⓘ right after it, and the
 *  switch at the right edge.
 *
 *  The ⓘ is kept out of the switch's own label, where a click on it would flip
 *  the switch: the switch is just its control, named by the text beside it,
 *  and a click on that text flips it the way a label's would. */
function MenuSwitch({
  label,
  info,
  checked,
  disabled,
  onChange,
}: {
  label: string;
  info: ReactNode;
  checked: boolean;
  disabled?: boolean;
  onChange: (checked: boolean) => void;
}) {
  const labelId = useId();
  return (
    <div className="flex items-center gap-2 py-1.5 text-sm">
      <span
        className={cx(
          "font-medium text-muted select-none",
          disabled ? "opacity-(--disabled-opacity)" : "cursor-pointer",
        )}
        id={labelId}
        onClick={() => !disabled && onChange(!checked)}
      >
        {label}
      </span>
      <InfoTip>{info}</InfoTip>
      <Switch
        aria-labelledby={labelId}
        className="ml-auto"
        isDisabled={disabled}
        isSelected={checked}
        onChange={onChange}
      >
        <Switch.Control>
          <Switch.Thumb />
        </Switch.Control>
      </Switch>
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
