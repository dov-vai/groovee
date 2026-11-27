import {
  FlameIcon,
  HeartbeatIcon,
  LightningIcon,
  MetronomeIcon,
  RainbowIcon,
  SparkleIcon,
  StarFourIcon,
  VibrateIcon,
} from "@phosphor-icons/react";
import { ToggleButton, ToggleButtonGroup } from "@heroui/react";
import type { ReactNode } from "react";
import { MAX_COLORS, type MusicConfig, type MusicPreset } from "../config";
import { ColorInput, ColorList } from "./ColorInput";
import { type LabelledPiece } from "./DevicePanel";
import { SectionHeading, SliderRow, SwitchRow } from "./ui";

// The device's music mode: the bars listen through their own microphone, so
// it works with no PC audio at all (a room, a TV).

const ICONS: Record<string, ReactNode> = {
  vivid: <SparkleIcon />,
  rhythm: <MetronomeIcon />,
  strike: <LightningIcon />,
  vibrate: <VibrateIcon />,
  beat: <HeartbeatIcon />,
  torch: <FlameIcon />,
  rainbowCircle: <RainbowIcon />,
  shiny: <StarFourIcon />,
};

export function MusicPanel({
  music,
  presets,
  pieces,
  playing,
  onChange,
}: {
  music: MusicConfig;
  presets: MusicPreset[];
  /** Pieces that take a fixed color of their own, labelled by where they sit. */
  pieces: LabelledPiece[];
  playing: boolean;
  onChange: (patch: Partial<MusicConfig>, playNow?: boolean) => void;
}) {
  const preset = presets.find((p) => p.name === music.preset) ?? presets[0];
  return (
    <div className="flex flex-col gap-1">
      <ToggleButtonGroup
        isDetached
        aria-label="Music mode"
        className="grid grid-cols-4 gap-1.5"
        // Not shown as picked while something else plays: picking it again
        // is how you play it.
        selectedKeys={playing ? [preset.name] : []}
        selectionMode="single"
        size="sm"
        onSelectionChange={(keys) => {
          const [k] = keys;
          onChange({ preset: String(k ?? preset.name) }, true);
        }}
      >
        {presets.map((p) => (
          <ToggleButton className="h-auto flex-col gap-1 py-2 text-xs" id={p.name} key={p.name}>
            <span className="text-lg">{ICONS[p.name]}</span>
            {p.label}
          </ToggleButton>
        ))}
      </ToggleButtonGroup>

      <SliderRow
        label="Sensitivity"
        max={99}
        min={0}
        step={1}
        value={music.sensitivity}
        onChange={(sensitivity) => onChange({ sensitivity })}
      />

      {preset.style && (
        <SwitchRow checked={music.soft} label="Soft" onChange={(soft) => onChange({ soft })} />
      )}

      {preset.colorList ? (
        <>
          <SectionHeading>Colors</SectionHeading>
          <ColorList colors={music.colors} max={MAX_COLORS} onChange={(colors) => onChange({ colors })} />
        </>
      ) : (
        pieces.length > 0 && (
          <>
            <SwitchRow
              checked={!music.fixedColor}
              label="Auto color"
              onChange={(auto) => onChange({ fixedColor: !auto })}
            />
            {music.fixedColor &&
              pieces.map(({ index, label }) => (
                <div className="flex items-center justify-between py-1 text-sm" key={index}>
                  <span>{label}</span>
                  <ColorInput
                    label={label}
                    value={music.pieceColors[index] ?? "#ff0000"}
                    onChange={(c) => {
                      const pieceColors = [...music.pieceColors];
                      for (let i = 0; i <= index; i++) pieceColors[i] ??= "#ff0000";
                      pieceColors[index] = c;
                      onChange({ pieceColors });
                    }}
                  />
                </div>
              ))}
          </>
        )
      )}
    </div>
  );
}
