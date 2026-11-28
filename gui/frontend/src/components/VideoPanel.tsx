import { useState } from "react";
import { ArrowsClockwiseIcon } from "@phosphor-icons/react";
import { Button } from "@heroui/react";
import { clearRestoreToken } from "../api";
import type { VideoConfig } from "../config";
import { Row, SliderRow, SwitchRow } from "./ui";

export function VideoPanel({
  video,
  onChange,
  onMonitorCleared,
}: {
  video: VideoConfig;
  onChange: (patch: Partial<VideoConfig>) => void;
  /** The remembered monitor was forgotten; it is shared by all devices. */
  onMonitorCleared: () => void;
}) {
  return (
    <>
      <Row label="Shared screen">
        <RepickButton onCleared={onMonitorCleared} />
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

    </>
  );
}

// RepickButton forgets the remembered monitor (capture.restoreToken, shared by
// all devices). onCleared drops it from the edited config too, or the next
// auto-save would write the old one back. The daemon notices the cleared
// token and reopens the portal, so the picker returns — right away if video sync
// is running, otherwise the next time it starts. The button confirms in place,
// since with video off there's nothing else to see.
function RepickButton({ onCleared }: { onCleared: () => void }) {
  const [result, setResult] = useState("");

  const click = async () => {
    try {
      await clearRestoreToken();
      onCleared();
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
