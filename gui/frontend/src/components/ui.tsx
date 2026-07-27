import { useEffect, useState, type ReactNode } from "react";
import { PlusIcon, XIcon } from "@phosphor-icons/react";

// Shared building blocks for the form. Everything here is presentational and
// fully controlled — value in, change out — so the config in App.tsx stays the
// single source of truth.

export const cx = (...classes: (string | false | undefined)[]) => classes.filter(Boolean).join(" ");

/** Trims trailing float noise off slider values (0.30000000000000004 → 0.3). */
const round2 = (v: number) => String(Math.round(v * 100) / 100);

export function Card({
  title,
  icon,
  action,
  children,
}: {
  title?: ReactNode;
  icon?: ReactNode;
  /** Optional control shown on the heading row (e.g. Rescan). */
  action?: ReactNode;
  children: ReactNode;
}) {
  const heading = title && (
    <h2>
      {icon}
      {title}
    </h2>
  );
  return (
    <section className="card">
      {action ? (
        <div className="card-head">
          {heading}
          {action}
        </div>
      ) : (
        heading
      )}
      {children}
    </section>
  );
}

export const SubHead = ({ children }: { children: ReactNode }) => (
  <div className="sub-head">{children}</div>
);

/** Field is the standard row: label on the left, control (and value) on the right. */
export function Field({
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
    <div className={cx("field", className)}>
      <label>
        {icon}
        {label}
      </label>
      {children}
    </div>
  );
}

export function Slider({
  label,
  icon,
  className,
  value,
  min,
  max,
  step,
  format = round2,
  onChange,
}: {
  label: ReactNode;
  icon?: ReactNode;
  className?: string;
  value: number;
  min: number;
  max: number;
  step: number;
  format?: (v: number) => string;
  onChange: (v: number) => void;
}) {
  return (
    <Field label={label} icon={icon} className={className}>
      <input
        type="range"
        min={min}
        max={max}
        step={step}
        value={value}
        onChange={(e) => onChange(parseFloat(e.target.value))}
      />
      <output>{format(value)}</output>
    </Field>
  );
}

export function Toggle({
  label,
  checked,
  onChange,
}: {
  label: ReactNode;
  checked: boolean;
  onChange: (checked: boolean) => void;
}) {
  return (
    <Field label={label} className="toggle">
      <label className="switch">
        <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} />
        <span />
      </label>
    </Field>
  );
}

export function TextField({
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
    <Field label={label}>
      <input
        type="text"
        value={value}
        placeholder={placeholder}
        onChange={(e) => onChange(e.target.value)}
      />
    </Field>
  );
}

/** NumberInput keeps what you typed while you type it — a controlled number
 *  input that parsed on every keystroke would fight you the moment the field
 *  goes empty. Only parseable input is reported; anything else leaves the last
 *  good value in place. */
export function NumberInput({
  value,
  min,
  max,
  fallback,
  onChange,
}: {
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
    <input
      type="number"
      min={min}
      max={max}
      step={1}
      value={text}
      onChange={(e) => {
        setText(e.target.value);
        const n = parseInt(e.target.value, 10);
        if (e.target.value !== "") onChange(n || fallback);
      }}
      onBlur={() => setText(String(value))}
    />
  );
}

export interface Option {
  value: string;
  label: string;
}

export function SelectField({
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
    <Field label={label}>
      <select value={value} onChange={(e) => onChange(e.target.value)}>
        {options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
    </Field>
  );
}

export const Chip = ({
  active,
  onClick,
  children,
}: {
  active: boolean;
  onClick: () => void;
  children: ReactNode;
}) => (
  <button type="button" className={cx("chip", active && "on")} onClick={onClick}>
    {children}
  </button>
);

export const RemoveButton = ({ onClick, label }: { onClick: () => void; label: string }) => (
  <button type="button" className="link" aria-label={label} onClick={onClick}>
    <XIcon />
  </button>
);

/** AddButton is the "+ thing" control under a list of rows. */
export const AddButton = ({ onClick, children }: { onClick: () => void; children: ReactNode }) => (
  <button type="button" className="ghost small" onClick={onClick}>
    <PlusIcon /> {children}
  </button>
);
