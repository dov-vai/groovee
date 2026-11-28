import { useEffect, useMemo, useState } from "react";
import { ArrowCounterClockwiseIcon } from "@phosphor-icons/react";
import { Button } from "@heroui/react";
import { audioSources, defaultDevice, type AudioSource } from "../api";
import type { AudioConfig, BassBounce } from "../config";
import { CollapsibleSection, Hint, SelectRow, SliderRow, type Option } from "./ui";
import { ThemePicker } from "./ThemePicker";

// Effects flagged `bass` read the bass envelope, so the bass-tuning sliders
// apply to them. Band split runs purely off the normalized spectral bands, so
// its tuning sliders would do nothing and stay hidden.
const EFFECTS = [
  { value: "bassBounce", label: "Bass bounce", bass: true },
  { value: "gravity", label: "Gravity", bass: true },
  { value: "scroll", label: "Scroll", bass: true },
  { value: "bandSplit", label: "Band split", bass: false },
];

export function AudioPanel({
  audio,
  source,
  onChange,
  onSourceChange,
}: {
  audio: AudioConfig;
  /** The capture source, shared by all devices rather than part of `audio`. */
  source: string;
  onChange: (patch: Partial<AudioConfig>) => void;
  onSourceChange: (source: string) => void;
}) {
  const sources = useAudioSources(source);
  const bass = audio.bassBounce;
  const editBass = (patch: Partial<BassBounce>) => onChange({ bassBounce: { ...bass, ...patch } });

  // resetTuning restores the bass sliders to the backend defaults (the same
  // values the daemon ships with), without touching the device or theme.
  const resetTuning = async () => {
    const { attack, release, bassCutoffHz, gain, contrast } = (await defaultDevice("", "")).audio
      .bassBounce;
    editBass({ attack, release, bassCutoffHz, gain, contrast });
  };

  return (
    <>
      <SelectRow
        label="Effect"
        options={EFFECTS}
        value={audio.effect}
        onChange={(effect) => onChange({ effect })}
      />
      <SelectRow
        label="Source"
        options={sources}
        value={source}
        onChange={onSourceChange}
      />
      <Hint>Shared by all devices.</Hint>
      <SliderRow
        label="Frame rate"
        max={60}
        min={10}
        step={1}
        value={audio.fps}
        onChange={(fps) => onChange({ fps })}
      />

      <ThemePicker theme={bass.theme} onChange={(theme) => editBass({ theme })} />

      {EFFECTS.find((e) => e.value === audio.effect)?.bass && (
        <CollapsibleSection title="Bass tuning">
          <div className="flex justify-end">
            <Button size="sm" variant="ghost" onPress={() => void resetTuning()}>
              <ArrowCounterClockwiseIcon /> Reset to defaults
            </Button>
          </div>
          <SliderRow
            label="Attack"
            max={1}
            min={0.02}
            step={0.01}
            value={bass.attack}
            onChange={(attack) => editBass({ attack })}
          />
          <SliderRow
            label="Release"
            max={1}
            min={0.01}
            step={0.01}
            value={bass.release}
            onChange={(release) => editBass({ release })}
          />
          <SliderRow
            label="Bass cutoff"
            unit="Hz"
            max={400}
            min={20}
            step={5}
            value={bass.bassCutoffHz}
            onChange={(bassCutoffHz) => editBass({ bassCutoffHz })}
          />
          <SliderRow
            label="Gain"
            max={5}
            min={0.2}
            step={0.1}
            value={bass.gain}
            onChange={(gain) => editBass({ gain })}
          />
          <SliderRow
            label="Contrast"
            max={3}
            min={1}
            step={0.1}
            value={bass.contrast}
            onChange={(contrast) => editBass({ contrast })}
          />
        </CollapsibleSection>
      )}
    </>
  );
}

// useAudioSources lists the capture sources the daemon can see, always offering
// the default output. A configured source that's currently missing (device
// unplugged, daemon not running) is kept as an option so saving doesn't silently
// switch it to something else.
function useAudioSources(current: string): Option[] {
  const [sources, setSources] = useState<AudioSource[]>([]);

  useEffect(() => {
    audioSources()
      .then((s) => setSources(s ?? []))
      .catch(() => setSources([]));
  }, []);

  return useMemo(() => {
    const options: Option[] = [
      { value: "", label: "Default output" },
      ...sources.map((s) => ({ value: s.Name, label: s.Description || s.Name })),
    ];
    if (current && !options.some((o) => o.value === current)) {
      options.push({ value: current, label: current });
    }
    return options;
  }, [sources, current]);
}
