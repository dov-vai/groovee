import { useState } from "react";
import { SlidersIcon } from "@phosphor-icons/react";
import {
  DEFAULT_LAYOUT,
  type BarConfig,
  type DeviceConfig,
  type LayoutConfig,
  type OnLock,
  type SessionConfig,
} from "../config";
import {
  AddButton,
  Field,
  NumberInput,
  RemoveButton,
  SelectField,
  SubHead,
  TextField,
  Toggle,
} from "./ui";

// Device-level settings that most people never touch: manual entry (when
// discovery finds nothing), lock behaviour, and the geometry override.

const ON_LOCK = [
  { value: "off", label: "Turn off" },
  { value: "keepAudio", label: "Keep audio sync running" },
  { value: "ignore", label: "Do nothing" },
];

export function AdvancedCard({
  open,
  onOpenChange,
  device,
  onDeviceChange,
  session,
  onSessionChange,
  layout,
  onLayoutChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  device: DeviceConfig;
  onDeviceChange: (patch: Partial<DeviceConfig>) => void;
  session: SessionConfig;
  onSessionChange: (patch: Partial<SessionConfig>) => void;
  layout: LayoutConfig | undefined;
  onLayoutChange: (layout: LayoutConfig | undefined) => void;
}) {
  return (
    <details
      className="card adv-card"
      open={open}
      onToggle={(e) => onOpenChange(e.currentTarget.open)}
    >
      <summary>
        <SlidersIcon /> Advanced
      </summary>

      <SubHead>Manual device</SubHead>
      <TextField
        label="IP address"
        placeholder="192.168.1.200"
        value={device.ip}
        onChange={(ip) => onDeviceChange({ ip: ip.trim() })}
      />
      <TextField
        label="Model"
        placeholder="H6046"
        value={device.model}
        onChange={(model) => onDeviceChange({ model: model.trim() })}
      />

      <SubHead>When the screen locks</SubHead>
      <SelectField
        label="Lights"
        value={session.onLock}
        options={ON_LOCK}
        onChange={(onLock) => onSessionChange({ onLock: onLock as OnLock })}
      />
      <p className="hint">Restored on unlock. Sleep always turns them off.</p>

      <SubHead>Geometry override</SubHead>
      <LayoutEditor layout={layout} onChange={onLayoutChange} />
    </details>
  );
}

// LayoutEditor keeps its own draft so switching the override off and back on
// doesn't discard what was typed; the config only carries a layout while the
// override is on (absent means "derive it from the model").
function LayoutEditor({
  layout,
  onChange,
}: {
  layout: LayoutConfig | undefined;
  onChange: (layout: LayoutConfig | undefined) => void;
}) {
  const [draft, setDraft] = useState<LayoutConfig>(layout ?? DEFAULT_LAYOUT);

  const edit = (patch: Partial<LayoutConfig>) => {
    const next = { ...draft, ...patch };
    setDraft(next);
    onChange(next);
  };
  const editBar = (i: number, patch: Partial<BarConfig>) =>
    edit({ bars: draft.bars.map((b, j) => (j === i ? { ...b, ...patch } : b)) });

  return (
    <>
      <Toggle
        label="Override"
        checked={layout !== undefined}
        onChange={(on) => onChange(on ? draft : undefined)}
      />
      {layout && (
        <>
          <Field label="Total segments">
            <NumberInput
              min={1}
              max={255}
              fallback={1}
              value={layout.segments}
              onChange={(segments) => edit({ segments })}
            />
          </Field>

          <SubHead>Bars</SubHead>
          {layout.bars.map((b, i) => (
            <div className="barrow field" key={i}>
              <span className="muted">start</span>
              <NumberInput
                min={0}
                fallback={0}
                value={b.start}
                onChange={(start) => editBar(i, { start })}
              />
              <span className="muted">count</span>
              <NumberInput
                min={1}
                fallback={1}
                value={b.count}
                onChange={(count) => editBar(i, { count })}
              />
              <RemoveButton
                label={`Remove bar ${i}`}
                onClick={() => edit({ bars: layout.bars.filter((_, j) => j !== i) })}
              />
            </div>
          ))}
          <AddButton onClick={() => edit({ bars: [...layout.bars, { start: 0, count: 10 }] })}>
            bar
          </AddButton>
        </>
      )}
    </>
  );
}
