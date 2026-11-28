import { useState } from "react";
import { GearIcon, MinusIcon, PlusIcon } from "@phosphor-icons/react";
import { Button, Modal, Tooltip } from "@heroui/react";
import {
  DEFAULT_LAYOUT,
  type BarConfig,
  type DeviceSettings,
  type LayoutConfig,
  type OnExit,
  type OnLock,
  type SessionConfig,
} from "../config";
import type { Zoom } from "../hooks/useZoom";
import { useProduct } from "./DeviceIcon";
import {
  AddButton,
  Hint,
  NumberBox,
  RemoveButton,
  Row,
  SectionHeading,
  SelectRow,
  SwitchRow,
} from "./ui";

// How the app behaves, as opposed to what the lights are doing: how big the
// window draws itself, what it does to the lights when the desktop locks or the
// machine shuts down, and how many segments it believes the bars have. All of it
// gets set once and then forgotten, so it lives behind a gear rather than taking
// room in the main column. Manual device entry used to sit here too; it belongs
// with the picker.

const ON_LOCK = [
  { value: "off", label: "Turn off" },
  { value: "keepAudio", label: "Keep audio sync running" },
  { value: "ignore", label: "Do nothing" },
];

const ON_EXIT = [
  { value: "off", label: "Turn off" },
  { value: "ignore", label: "Do nothing" },
];

export function SettingsModal({
  zoom,
  setZoom,
  session,
  onSessionChange,
  device,
  onLayoutChange,
}: Zoom & {
  session: SessionConfig;
  onSessionChange: (patch: Partial<SessionConfig>) => void;
  /** The selected device, whose geometry is edited here; none before one is set up. */
  device: DeviceSettings | undefined;
  onLayoutChange: (layout: LayoutConfig | undefined) => void;
}) {
  const product = useProduct(device?.model ?? "");
  return (
    <Modal>
      <Tooltip>
        <Tooltip.Trigger>
          <Button isIconOnly aria-label="Settings" variant="ghost">
            <GearIcon />
          </Button>
        </Tooltip.Trigger>
        <Tooltip.Content showArrow>
          <Tooltip.Arrow />
          Settings
        </Tooltip.Content>
      </Tooltip>

      <Modal.Backdrop variant="blur">
        <Modal.Container placement="center">
          <Modal.Dialog>
            <Modal.CloseTrigger />
            <Modal.Header>
              <Modal.Heading>Settings</Modal.Heading>
            </Modal.Header>
            <Modal.Body>
              <SectionHeading>Window</SectionHeading>
              <Row label="Scale">
                <ScaleControl setZoom={setZoom} zoom={zoom} />
              </Row>
              <Hint>Also on Ctrl + and Ctrl −, with Ctrl 0 to reset.</Hint>

              <SectionHeading>When the screen locks</SectionHeading>
              <SelectRow
                label="Lights"
                options={ON_LOCK}
                value={session.onLock}
                onChange={(onLock) => onSessionChange({ onLock: onLock as OnLock })}
              />
              <Hint>Restored on unlock. Sleep always turns them off.</Hint>

              <SectionHeading>When you shut down</SectionHeading>
              <SelectRow
                label="Lights"
                options={ON_EXIT}
                value={session.onExit}
                onChange={(onExit) => onSessionChange({ onExit: onExit as OnExit })}
              />
              <Hint>Also on logout and on Quit from the tray.</Hint>

              {device && (
                <>
                  <SectionHeading>
                    Light geometry: {device.name || product?.name || device.model}
                  </SectionHeading>
                  {/* Keyed so each device starts from its own draft. */}
                  <LayoutEditor key={device.ip} layout={device.layout} onChange={onLayoutChange} />
                </>
              )}
            </Modal.Body>
            <Modal.Footer>
              <Button slot="close" variant="secondary">
                Done
              </Button>
            </Modal.Footer>
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  );
}

/** One notch of scale per press — the same step the Ctrl +/− shortcuts take. */
const STEP = 0.1;

function ScaleControl({ zoom, setZoom }: Zoom) {
  return (
    <div className="flex items-center gap-1">
      <Button
        isIconOnly
        aria-label="Smaller"
        size="sm"
        variant="outline"
        onPress={() => setZoom(zoom - STEP)}
      >
        <MinusIcon />
      </Button>
      <span className="tabular w-14 text-center text-sm">{Math.round(zoom * 100)}%</span>
      <Button
        isIconOnly
        aria-label="Bigger"
        size="sm"
        variant="outline"
        onPress={() => setZoom(zoom + STEP)}
      >
        <PlusIcon />
      </Button>
      <Button className="ml-1" size="sm" variant="ghost" onPress={() => setZoom(1)}>
        Reset
      </Button>
    </div>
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
      <SwitchRow
        checked={layout !== undefined}
        description={layout ? undefined : "Derived from the model"}
        label="Set manually"
        onChange={(on) => onChange(on ? draft : undefined)}
      />
      {layout && (
        <>
          <Row label="Total segments">
            <NumberBox
              fallback={1}
              label="Total segments"
              max={255}
              min={1}
              value={layout.segments}
              onChange={(segments) => edit({ segments })}
            />
          </Row>

          <SectionHeading>Bars</SectionHeading>
          <div className="flex flex-col gap-2">
            {layout.bars.map((b, i) => (
              <div className="flex items-center gap-2" key={i}>
                <span className="tabular w-12 shrink-0 text-xs text-muted">bar {i}</span>
                <span className="text-xs text-muted">start</span>
                <NumberBox
                  fallback={0}
                  label={`Bar ${i} start segment`}
                  min={0}
                  value={b.start}
                  onChange={(start) => editBar(i, { start })}
                />
                <span className="text-xs text-muted">count</span>
                <NumberBox
                  fallback={1}
                  label={`Bar ${i} segment count`}
                  min={1}
                  value={b.count}
                  onChange={(count) => editBar(i, { count })}
                />
                <RemoveButton
                  label={`Remove bar ${i}`}
                  onPress={() => edit({ bars: layout.bars.filter((_, j) => j !== i) })}
                />
              </div>
            ))}
          </div>
          <AddButton onPress={() => edit({ bars: [...layout.bars, { start: 0, count: 10 }] })}>
            Add bar
          </AddButton>
        </>
      )}
    </>
  );
}
