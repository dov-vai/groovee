import {
  ChartBarIcon,
  FlameIcon,
  FlowerIcon,
  HeartbeatIcon,
  LightningIcon,
  MetronomeIcon,
  MusicNotesIcon,
  PaintBrushIcon,
  RabbitIcon,
  RainbowIcon,
  ShootingStarIcon,
  SparkleIcon,
  StarFourIcon,
  VibrateIcon,
  WaveSineIcon,
} from "@phosphor-icons/react";
import { ToggleButton, ToggleButtonGroup } from "@heroui/react";
import type { ReactNode } from "react";
import { MAX_COLORS, type MusicConfig, type MusicPreset } from "../config";
import { ColorInput, ColorList } from "./ColorInput";
import { type LabelledPiece } from "./DevicePanel";
import { Row, SectionHeading, SliderRow, SwitchRow } from "./ui";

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
  // Table lamp
  hopping: <RabbitIcon />,
  energic: <LightningIcon />,
  spectrum: <ChartBarIcon />,
  colorPainting: <PaintBrushIcon />,
  lightWaves: <WaveSineIcon />,
  dandelion: <FlowerIcon />,
  meteorShower: <ShootingStarIcon />,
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
  // The saved mode may be another model's (switching between the bars and the
  // lamp): any edit here then saves the mode shown, so the device gets one it
  // has rather than an error.
  const change = (patch: Partial<MusicConfig>, playNow?: boolean) =>
    onChange(music.preset === preset.name ? patch : { preset: preset.name, ...patch }, playNow);
  return (
    <div className="flex flex-col gap-1">
      <ToggleButtonGroup
        isDetached
        aria-label="Music mode"
        className="grid w-full grid-cols-4 gap-x-2 gap-y-3 pb-2"
        // Not shown as picked while something else plays: picking it again
        // is how you play it.
        selectedKeys={playing ? [preset.name] : []}
        selectionMode="single"
        size="sm"
        onSelectionChange={(keys) => {
          const [k] = keys;
          change({ preset: String(k ?? preset.name) }, true);
        }}
      >
        {presets.map((p) => (
          // The tile is the icon alone, all the same size; the label sits under
          // it, outside the tile, and wraps rather than widening the column.
          <ToggleButton
            className="group h-auto w-full min-w-0 flex-col items-center gap-1.5 bg-transparent p-0 hover:bg-transparent data-[selected=true]:bg-transparent"
            id={p.name}
            key={p.name}
          >
            <span className="grid size-12 place-items-center rounded-2xl bg-default text-xl transition-colors group-hover:bg-default-hover group-data-[selected=true]:bg-accent group-data-[selected=true]:text-accent-foreground">
              {ICONS[p.name] ?? <MusicNotesIcon />}
            </span>
            <span className="text-center text-xs leading-tight whitespace-normal text-muted group-data-[selected=true]:text-foreground">
              {p.label}
            </span>
          </ToggleButton>
        ))}
      </ToggleButtonGroup>

      <SliderRow
        label="Sensitivity"
        max={99}
        min={0}
        step={1}
        value={music.sensitivity}
        onChange={(sensitivity) => change({ sensitivity })}
      />

      {preset.style && (
        <SwitchRow checked={music.soft} label="Soft" onChange={(soft) => change({ soft })} />
      )}

      {preset.colorList ? (
        <>
          <SectionHeading>Colors</SectionHeading>
          <ColorList colors={music.colors} max={MAX_COLORS} onChange={(colors) => change({ colors })} />
        </>
      ) : (
        pieces.length > 0 && (
          <>
            <SwitchRow
              checked={!music.fixedColor}
              label="Auto color"
              onChange={(auto) => change({ fixedColor: !auto })}
            />
            {music.fixedColor &&
              pieces.map(({ index, label }) => (
                <Row key={index} label={label}>
                  <div>
                    <ColorInput
                      label={label}
                      value={music.pieceColors[index] ?? "#ff0000"}
                      onChange={(c) => {
                        const pieceColors = [...music.pieceColors];
                        for (let i = 0; i <= index; i++) pieceColors[i] ??= "#ff0000";
                        pieceColors[index] = c;
                        change({ pieceColors });
                      }}
                    />
                  </div>
                </Row>
              ))}
          </>
        )
      )}
    </div>
  );
}
