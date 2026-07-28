import { useState } from "react";
import { ArrowsClockwiseIcon } from "@phosphor-icons/react";
import { Button, ToggleButton, ToggleButtonGroup } from "@heroui/react";
import { clearRestoreToken } from "../api";
import type { BarMapping, VideoConfig } from "../config";
import {
  AddButton,
  CollapsibleSection,
  Hint,
  RemoveButton,
  Row,
  SliderRow,
  SwitchRow,
} from "./ui";

export function VideoPanel({
  video,
  onChange,
}: {
  video: VideoConfig;
  onChange: (patch: Partial<VideoConfig>) => void;
}) {
  const editMapping = (i: number, patch: Partial<BarMapping>) =>
    onChange({ mapping: video.mapping.map((m, j) => (j === i ? { ...m, ...patch } : m)) });

  return (
    <>
      <Row label="Shared screen">
        <RepickButton />
      </Row>
      <SliderRow
        label="Frame rate"
        max={60}
        min={10}
        step={1}
        value={video.fps}
        onChange={(fps) => onChange({ fps })}
      />
      <SliderRow
        label="Edge width"
        max={0.5}
        min={0.02}
        step={0.01}
        value={video.edgeFrac}
        onChange={(edgeFrac) => onChange({ edgeFrac })}
      />
      <SliderRow
        label="Smoothing"
        unit="ms"
        max={800}
        min={0}
        step={10}
        value={video.smoothing}
        onChange={(smoothing) => onChange({ smoothing })}
      />
      <SliderRow
        label="Fade out"
        unit="ms"
        max={2000}
        min={0}
        step={10}
        value={video.fadeOut}
        onChange={(fadeOut) => onChange({ fadeOut })}
      />
      <SliderRow
        label="Saturation"
        max={2}
        min={0.5}
        step={0.05}
        value={video.saturation}
        onChange={(saturation) => onChange({ saturation })}
      />
      <SwitchRow
        checked={video.gammaCorrect}
        label="Gamma correct"
        onChange={(gammaCorrect) => onChange({ gammaCorrect })}
      />

      <CollapsibleSection title="Bar mapping">
      <div className="flex flex-col gap-2">
        {video.mapping.map((m, i) => (
          <div className="flex items-center gap-2" key={i}>
            <span className="tabular w-12 shrink-0 text-xs text-muted">bar {i}</span>
            <ToggleButtonGroup
              disallowEmptySelection
              aria-label={`Screen edge for bar ${i}`}
              selectedKeys={[m.edge]}
              selectionMode="single"
              size="sm"
              onSelectionChange={(keys) => {
                const edge = [...keys][0];
                if (edge) editMapping(i, { edge: edge as BarMapping["edge"] });
              }}
            >
              <ToggleButton id="left">Left</ToggleButton>
              <ToggleButton id="right">
                <ToggleButtonGroup.Separator />
                Right
              </ToggleButton>
            </ToggleButtonGroup>
            <ToggleButton
              aria-label={`Flip bar ${i}`}
              isSelected={m.flip}
              size="sm"
              onChange={(flip) => editMapping(i, { flip })}
            >
              Flip
            </ToggleButton>
            <RemoveButton
              label={`Remove bar ${i}`}
              onPress={() => onChange({ mapping: video.mapping.filter((_, j) => j !== i) })}
            />
          </div>
        ))}
      </div>
      <AddButton
        onPress={() =>
          onChange({
            mapping: [
              ...video.mapping,
              { edge: video.mapping.length ? "right" : "left", flip: false },
            ],
          })
        }
      >
        Add bar
      </AddButton>
      <Hint>
        Each bar takes its colours from one side of the screen. Flip reverses which end of the bar
        gets the top of the screen.
      </Hint>
      </CollapsibleSection>
    </>
  );
}

// RepickButton forgets the remembered monitor. The daemon notices the cleared
// token and reopens the portal, so the picker returns — right away if video sync
// is running, otherwise the next time it starts. The button confirms in place,
// since with video off there's nothing else to see.
function RepickButton() {
  const [result, setResult] = useState("");

  const click = async () => {
    try {
      await clearRestoreToken();
      setResult("Cleared");
    } catch (e) {
      setResult(`Failed: ${e}`);
    }
    setTimeout(() => setResult(""), 1500);
  };

  return (
    <div>
      <Button size="sm" variant="outline" onPress={() => void click()}>
        {result || (
          <>
            <ArrowsClockwiseIcon /> Re-pick monitor
          </>
        )}
      </Button>
    </div>
  );
}
