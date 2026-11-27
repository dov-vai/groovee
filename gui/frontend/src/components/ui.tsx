import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { InfoIcon, PlusIcon, XIcon } from "@phosphor-icons/react";
import {
  Button,
  Card,
  Disclosure,
  Input,
  Label,
  ListBox,
  NumberField,
  Select,
  Slider,
  Switch,
  TextField,
  Tooltip,
} from "@heroui/react";

// The form rows. Every setting reads as `label — control — value`, on one line,
// because the window is a dense panel someone scans for the one thing they came
// to change. HeroUI's stacked field layout would triple its height.
//
// Everything here is fully controlled — value in, change out — so the config in
// App.tsx stays the single source of truth.

export const cx = (...classes: (string | false | undefined)[]) => classes.filter(Boolean).join(" ");

// Medium weight to match HeroUI's own slider and switch labels, which set it.
const LABEL = "flex min-w-0 items-center gap-2 text-sm font-medium text-muted";
const ROW = "grid grid-cols-[7.5rem_1fr] items-center gap-x-3";

/** Panel is a card of settings: an icon-led title, an optional control on the
 *  title row, then the rows themselves. */
export function Panel({
  title,
  icon,
  action,
  children,
}: {
  title: ReactNode;
  icon?: ReactNode;
  /** Optional control on the heading row (e.g. Rescan). */
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <Card className="mb-3.5 p-4">
      <Card.Header className="mb-2 flex min-h-8 flex-row items-center justify-between gap-3 p-0">
        <Card.Title className="flex items-center gap-2 text-sm font-semibold">
          <span className="text-accent">{icon}</span>
          {title}
        </Card.Title>
        {action}
      </Card.Header>
      <Card.Content className="p-0">{children}</Card.Content>
    </Card>
  );
}

/** InfoTip is a small ⓘ that explains something on hover or focus, for
 *  guidance you need once rather than every time you look. */
export function InfoTip({ children, label = "More info" }: { children: ReactNode; label?: string }) {
  return (
    <Tooltip delay={300}>
      <Tooltip.Trigger
        aria-label={label}
        className="grid place-items-center rounded-full text-muted transition-colors outline-none hover:text-foreground focus-visible:text-foreground"
      >
        <InfoIcon size="1.05em" />
      </Tooltip.Trigger>
      <Tooltip.Content showArrow className="max-w-60 text-xs leading-relaxed">
        <Tooltip.Arrow />
        {children}
      </Tooltip.Content>
    </Tooltip>
  );
}

/** SectionHeading names a group of settings. Mono and lettered out, matching the
 *  numeric readouts: both are the machine's vocabulary, not the reader's. */
export const SectionHeading = ({
  children,
  action,
}: {
  children: ReactNode;
  action?: ReactNode;
}) => (
  <div className="mt-5 mb-2 flex min-h-6 items-center justify-between gap-3 first:mt-0">
    <h3 className="font-mono text-[0.6875rem] tracking-[0.14em] text-muted uppercase">
      {children}
    </h3>
    {action}
  </div>
);

/** CollapsibleSection is a SectionHeading you can fold. Settings that get set
 *  once and then left alone live in here, so the rows you actually come back to
 *  fit on screen without scrolling past them. */
export function CollapsibleSection({
  title,
  defaultOpen = false,
  children,
}: {
  title: string;
  defaultOpen?: boolean;
  children: ReactNode;
}) {
  const [open, setOpen] = useState(defaultOpen);
  return (
    <Disclosure className="mt-5 first:mt-0" isExpanded={open} onExpandedChange={setOpen}>
      <Disclosure.Heading>
        <Button
          className="-mx-2 h-auto w-[calc(100%+1rem)] justify-start gap-2 px-2 py-1.5 font-mono text-[0.6875rem] tracking-[0.14em] text-muted uppercase"
          slot="trigger"
          variant="ghost"
        >
          {title}
          <Disclosure.Indicator />
        </Button>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body className="pt-1">{children}</Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}

export const Hint = ({ children }: { children: ReactNode }) => (
  <p className="mt-1.5 text-xs leading-relaxed text-muted">{children}</p>
);

/** Row is the standard line: label on the left, control on the right. */
export function Row({
  label,
  icon,
  className,
  children,
}: {
  label: ReactNode;
  icon?: ReactNode;
  className?: string;
  children: ReactNode;
}) {
  return (
    <div className={cx(ROW, "py-1.5", className)}>
      <span className={LABEL}>
        {icon}
        {label}
      </span>
      {children}
    </div>
  );
}

/** How many decimals a step implies, so 0.05 shows "1.25" and 10 shows "400". */
const decimalsFor = (step: number) => Math.max(0, -Math.floor(Math.log10(step)));

/** snap puts a typed number on the same grid the slider handle moves along, then
 *  trims the float noise that lands there (0.30000000000000004 → 0.3). */
function snap(v: number, min: number, max: number, step: number) {
  const stepped = min + Math.round((v - min) / step) * step;
  const clamped = Math.min(Math.max(stepped, min), max);
  return Number(clamped.toFixed(decimalsFor(step)));
}

export function SliderRow({
  label,
  icon,
  unit,
  className,
  value,
  min,
  max,
  step,
  onChange,
}: {
  label: string;
  icon?: ReactNode;
  /** Shown after the value and left out of the editable text (%, ms, Hz). */
  unit?: string;
  className?: string;
  value: number;
  min: number;
  max: number;
  step: number;
  onChange: (v: number) => void;
}) {
  return (
    <Slider
      // The stock .slider grid is two rows (label/output, then a full-width
      // track). This row puts all three on one line, which needs its own areas —
      // the columns alone would leave the track spanning only part of the row.
      className={cx(
        "grid grid-cols-[7.5rem_1fr_4.5rem] items-center gap-x-3 py-1.5",
        "[grid-template-areas:'label_track_output']",
        className,
      )}
      maxValue={max}
      minValue={min}
      step={step}
      value={value}
      onChange={(v) => onChange(v as number)}
    >
      <Label className={LABEL}>
        {icon}
        {label}
      </Label>
      <Slider.Track>
        <Slider.Fill />
        <Slider.Thumb />
      </Slider.Track>
      <ValueBox
        label={label}
        max={max}
        min={min}
        step={step}
        unit={unit}
        value={value}
        onChange={onChange}
      />
    </Slider>
  );
}

/** ValueBox shows the slider's value and takes a typed one back. It reads as
 *  plain text until you reach for it, so the column still scans as a list of
 *  numbers rather than a wall of input boxes.
 *
 *  Typing is only reported on Enter or blur: pushing every keystroke would send
 *  "1" and "15" to the device on the way to 150. */
function ValueBox({
  label,
  value,
  min,
  max,
  step,
  unit,
  onChange,
}: {
  label: string;
  value: number;
  min: number;
  max: number;
  step: number;
  unit?: string;
  onChange: (v: number) => void;
}) {
  const shown = value.toFixed(decimalsFor(step));
  const [text, setText] = useState(shown);
  useEffect(() => setText(shown), [shown]);

  const commit = () => {
    const n = parseFloat(text);
    if (Number.isFinite(n)) onChange(snap(n, min, max, step));
    setText(shown); // resync whatever was typed with what the value became
  };

  return (
    <div className="flex items-center justify-end gap-0.5 rounded-md border border-transparent px-1 transition-colors [grid-area:output] hover:border-border focus-within:border-accent focus-within:bg-field">
      <input
        aria-label={`${label} value`}
        className="tabular w-full min-w-0 bg-transparent py-0.5 text-right text-[0.8125rem] text-foreground outline-none"
        inputMode="decimal"
        value={text}
        onBlur={commit}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter") commit();
          if (e.key === "Escape") setText(shown);
          // Arrows belong to the text cursor here, not the slider handle.
          e.stopPropagation();
        }}
      />
      {unit && <span className="shrink-0 text-[0.6875rem] text-muted">{unit}</span>}
    </div>
  );
}

export function SwitchRow({
  label,
  description,
  checked,
  disabled,
  onChange,
}: {
  label: ReactNode;
  description?: ReactNode;
  checked: boolean;
  disabled?: boolean;
  onChange: (checked: boolean) => void;
}) {
  return (
    <Switch className="w-full py-1.5" isDisabled={disabled} isSelected={checked} onChange={onChange}>
      <Switch.Content className={cx(ROW, "w-full text-sm")}>
        <span className={LABEL}>{label}</span>
        <span className="flex items-center gap-3">
          <Switch.Control>
            <Switch.Thumb />
          </Switch.Control>
          {description && <span className="text-xs text-muted">{description}</span>}
        </span>
      </Switch.Content>
    </Switch>
  );
}

export function TextRow({
  label,
  value,
  placeholder,
  onChange,
}: {
  label: ReactNode;
  value: string;
  placeholder?: string;
  onChange: (v: string) => void;
}) {
  return (
    <TextField className={cx(ROW, "py-1.5")} value={value} onChange={onChange}>
      <Label className={LABEL}>{label}</Label>
      <Input className="tabular w-full text-[0.8125rem]" placeholder={placeholder} />
    </TextField>
  );
}

/** NumberBox keeps what you typed while you type it — a controlled number input
 *  that parsed on every keystroke would fight you the moment the field goes
 *  empty. Only parseable input is reported; anything else leaves the last good
 *  value in place. */
export function NumberBox({
  label,
  value,
  min,
  max,
  fallback,
  onChange,
}: {
  /** Accessible name; these sit in unlabelled grids of start/count pairs. */
  label: string;
  value: number;
  min?: number;
  max?: number;
  /** Substituted for input that parses to 0/NaN (e.g. a count of 0). */
  fallback: number;
  onChange: (v: number) => void;
}) {
  const [text, setText] = useState(String(value));
  useEffect(() => setText(String(value)), [value]);

  return (
    <NumberField
      aria-label={label}
      className="w-[5.5rem]"
      maxValue={max}
      minValue={min}
      value={value}
      onChange={(v) => v !== undefined && onChange(v || fallback)}
    >
      <NumberField.Group className="w-full">
        <NumberField.Input
          className="tabular text-[0.8125rem]"
          value={text}
          onBlur={() => setText(String(value))}
          onChange={(e) => {
            setText(e.target.value);
            const n = parseInt(e.target.value, 10);
            if (e.target.value !== "") onChange(n || fallback);
          }}
        />
      </NumberField.Group>
    </NumberField>
  );
}

export interface Option {
  value: string;
  label: string;
}

export function SelectRow({
  label,
  value,
  options,
  onChange,
}: {
  label: ReactNode;
  value: string;
  options: Option[];
  onChange: (v: string) => void;
}) {
  return (
    <Select className={cx(ROW, "py-1.5")} value={value} onChange={(v) => onChange(String(v ?? ""))}>
      <Label className={LABEL}>{label}</Label>
      <Select.Trigger className="w-full">
        <Select.Value className="min-w-0 truncate" />
        <Select.Indicator />
      </Select.Trigger>
      {/* Capped, because sound servers name their sources at length and the menu
          would otherwise grow to fit the longest one. Full name on hover. */}
      <Select.Popover className="max-w-[min(26rem,calc(100vw-3rem))]">
        <ListBox>
          {options.map((o) => (
            <ListBox.Item key={o.value} id={o.value} textValue={o.label}>
              <span className="min-w-0 truncate" title={o.label}>
                {o.label}
              </span>
              <ListBox.ItemIndicator />
            </ListBox.Item>
          ))}
        </ListBox>
      </Select.Popover>
    </Select>
  );
}

export const RemoveButton = ({ onPress, label }: { onPress: () => void; label: string }) => (
  <Button isIconOnly aria-label={label} size="sm" variant="ghost" onPress={onPress}>
    <XIcon />
  </Button>
);

/** AddButton is the "+ thing" control under a list of rows. */
export const AddButton = ({ onPress, children }: { onPress: () => void; children: ReactNode }) => (
  <Button className="mt-2" size="sm" variant="outline" onPress={onPress}>
    <PlusIcon /> {children}
  </Button>
);

/** PlayingDot marks the tab whose effect is playing on the lights, so the tab
 *  bars point the way to it. */
export const PlayingDot = () => (
  <span className="size-1.5 shrink-0 rounded-full bg-accent">
    <span className="sr-only">(playing)</span>
  </span>
);

/** How long AutoHeight takes to reach a new height. */
const HEIGHT_MS = 200;

/** AutoHeight eases its content's height changes instead of snapping to them:
 *  switching to a shorter tab would otherwise shrink the page at once, and the
 *  window, scrolled down, would jump to catch up. CSS can't transition to
 *  height: auto in WebKitGTK, so the content's height is watched and set
 *  explicitly. It clips only while moving, so rings and shadows at the edges
 *  aren't cut off once it settles. */
export function AutoHeight({ children }: { children: ReactNode }) {
  const inner = useRef<HTMLDivElement>(null);
  const [height, setHeight] = useState<number>();
  const [moving, setMoving] = useState(false);

  useLayoutEffect(() => {
    const el = inner.current;
    if (!el) return;
    const observer = new ResizeObserver(() => {
      const next = el.offsetHeight;
      setHeight((cur) => {
        // With reduced motion nothing animates, so no transitionend would
        // come to stop the clipping.
        const animates = !matchMedia("(prefers-reduced-motion: reduce)").matches;
        if (cur !== undefined && cur !== next && animates) setMoving(true);
        return next;
      });
    });
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  return (
    <div
      className="motion-safe:transition-[height] motion-safe:ease-out"
      style={{ height, overflow: moving ? "hidden" : undefined, transitionDuration: `${HEIGHT_MS}ms` }}
      onTransitionEnd={(e) => {
        if (e.target === e.currentTarget) setMoving(false);
      }}
    >
      <div ref={inner}>{children}</div>
    </div>
  );
}
