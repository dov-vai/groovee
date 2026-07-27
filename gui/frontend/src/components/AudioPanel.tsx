import { useEffect, useMemo, useState } from "react";
import { ArrowsClockwiseIcon, WaveformIcon } from "@phosphor-icons/react";
import { audioSources, loadDefaults, type AudioSource } from "../api";
import type { AudioConfig, BassBounce } from "../config";
import { Card, SelectField, Slider, type Option } from "./ui";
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
  onChange,
}: {
  audio: AudioConfig;
  onChange: (patch: Partial<AudioConfig>) => void;
}) {
  const sources = useAudioSources(audio.source);
  const bass = audio.bassBounce;
  const editBass = (patch: Partial<BassBounce>) =>
    onChange({ bassBounce: { ...bass, ...patch } });

  // resetTuning restores the bass sliders to the backend defaults (the same
  // values the daemon ships with), without touching the device or theme.
  const resetTuning = async () => {
    const { attack, release, bassCutoffHz, gain, contrast } = (await loadDefaults()).audio.bassBounce;
    editBass({ attack, release, bassCutoffHz, gain, contrast });
  };

  return (
    <Card title="Audio settings" icon={<WaveformIcon />}>
      <SelectField
        label="Effect"
        value={audio.effect}
        options={EFFECTS}
        onChange={(effect) => onChange({ effect })}
      />
      <SelectField
        label="Source"
        value={audio.source}
        options={sources}
        onChange={(source) => onChange({ source })}
      />
      <Slider label="Frame rate" min={10} max={60} step={1} value={audio.fps} onChange={(fps) => onChange({ fps })} />

      {EFFECTS.find((e) => e.value === audio.effect)?.bass && (
        <>
          <div className="sub-head params-head">
            Bass tuning
            <button className="link" type="button" onClick={() => void resetTuning()}>
              <ArrowsClockwiseIcon /> Reset
            </button>
          </div>
          <Slider label="Attack" min={0.02} max={1} step={0.01} value={bass.attack} onChange={(attack) => editBass({ attack })} />
          <Slider label="Release" min={0.01} max={1} step={0.01} value={bass.release} onChange={(release) => editBass({ release })} />
          <Slider label="Bass cutoff" min={20} max={400} step={5} value={bass.bassCutoffHz} onChange={(bassCutoffHz) => editBass({ bassCutoffHz })} />
          <Slider label="Gain" min={0.2} max={5} step={0.1} value={bass.gain} onChange={(gain) => editBass({ gain })} />
          <Slider label="Contrast" min={1} max={3} step={0.1} value={bass.contrast} onChange={(contrast) => editBass({ contrast })} />
        </>
      )}

      <ThemePicker theme={bass.theme} onChange={(theme) => editBass({ theme })} />
    </Card>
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
