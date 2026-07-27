import { useState } from "react";
import { ArrowsClockwiseIcon, MonitorIcon } from "@phosphor-icons/react";
import { clearRestoreToken } from "../api";
import type { BarMapping, VideoConfig } from "../config";
import { AddButton, Card, Chip, Field, RemoveButton, Slider, SubHead, Toggle } from "./ui";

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
    <Card title="Video settings" icon={<MonitorIcon />}>
      <Field label="Shared screen">
        <RepickButton />
      </Field>
      <Slider label="Frame rate" min={10} max={60} step={1} value={video.fps} onChange={(fps) => onChange({ fps })} />
      <Slider label="Edge width" min={0.02} max={0.5} step={0.01} value={video.edgeFrac} onChange={(edgeFrac) => onChange({ edgeFrac })} />
      <Slider label="Smoothing (ms)" min={0} max={800} step={10} value={video.smoothing} onChange={(smoothing) => onChange({ smoothing })} />
      <Slider label="Fade out (ms)" min={0} max={2000} step={10} value={video.fadeOut} onChange={(fadeOut) => onChange({ fadeOut })} />
      <Slider label="Saturation" min={0.5} max={2} step={0.05} value={video.saturation} onChange={(saturation) => onChange({ saturation })} />
      <Toggle
        label="Gamma correct"
        checked={video.gammaCorrect}
        onChange={(gammaCorrect) => onChange({ gammaCorrect })}
      />

      <SubHead>Bar mapping</SubHead>
      <div className="maps">
        {video.mapping.map((m, i) => (
          <div className="maprow" key={i}>
            <span className="barlabel">bar {i}</span>
            <div className="chips edge">
              <Chip active={m.edge === "left"} onClick={() => editMapping(i, { edge: "left" })}>
                Left
              </Chip>
              <Chip active={m.edge === "right"} onClick={() => editMapping(i, { edge: "right" })}>
                Right
              </Chip>
            </div>
            <Chip active={m.flip} onClick={() => editMapping(i, { flip: !m.flip })}>
              Flip
            </Chip>
            <RemoveButton
              label={`Remove bar ${i}`}
              onClick={() => onChange({ mapping: video.mapping.filter((_, j) => j !== i) })}
            />
          </div>
        ))}
      </div>
      <AddButton
        onClick={() =>
          onChange({
            mapping: [...video.mapping, { edge: video.mapping.length ? "right" : "left", flip: false }],
          })
        }
      >
        bar
      </AddButton>
    </Card>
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
    <button className="ghost small" type="button" onClick={() => void click()}>
      {result || (
        <>
          <ArrowsClockwiseIcon /> Re-pick monitor
        </>
      )}
    </button>
  );
}
