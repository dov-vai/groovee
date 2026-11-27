import { MusicNotesIcon, PaintBrushIcon, PaletteIcon, SparkleIcon } from "@phosphor-icons/react";
import { ToggleButton, ToggleButtonGroup } from "@heroui/react";
import { type ReactNode, useEffect, useState } from "react";
import { features as loadFeatures, pieces as loadPieces } from "../api";
import {
  type AppConfig,
  type DeviceMode,
  type EffectChange,
  type Features,
  isDeviceMode,
  type PieceInfo,
  resolvePlacements,
  type SceneConfig,
  type Side,
} from "../config";
import { type ColorPiece, ColorPanel } from "./ColorPanel";
import { DIYPanel } from "./DIYPanel";
import { MusicPanel } from "./MusicPanel";
import { ScenePanel } from "./ScenePanel";

// The Device tab: effects the lights play by themselves, with groovee only
// telling them what to play. Opening it plays nothing (the lights keep showing
// what they had, which is what "off" means); picking or editing something in
// one of its sub-tabs plays that.

interface SubTab {
  id: DeviceMode;
  name: string;
  icon: ReactNode;
  panel: ReactNode;
}

/** A piece that can be given its own color, named with where it sits ("Bar 1
 *  (left)"), so the device's own numbering never stands alone. */
export interface LabelledPiece {
  index: number;
  label: string;
}

const SIDE_LABEL: Record<Side, string> = { left: "left", above: "top", below: "bottom", right: "right" };

const pieceLabel = (p: PieceInfo, side: Side) => `${p.name} (${SIDE_LABEL[side]})`;

const NO_FEATURES: Features = { musicPresets: [], segmentColors: 0, diyStyles: [] };

export function DevicePanel({
  cfg,
  onScenePick,
  onEffectChange,
}: {
  cfg: AppConfig;
  onScenePick: (scene: SceneConfig) => Promise<void>;
  onEffectChange: EffectChange;
}) {
  const { model } = cfg.device;
  const [features, setFeatures] = useState<Features>(NO_FEATURES);
  const [pieces, setPieces] = useState<PieceInfo[]>([]);
  useEffect(() => {
    let live = true;
    void loadFeatures(model).then((f) => live && setFeatures(f), () => {});
    void loadPieces(model, cfg.layout).then((p) => live && setPieces(p), () => {});
    return () => {
      live = false;
    };
  }, [model, cfg.layout]);

  const placements = resolvePlacements(pieces, cfg.device.placement);
  const colorPieces: LabelledPiece[] = pieces
    .map((p, index) => ({ p, index }))
    .filter(({ p }) => p.canSwitch)
    .map(({ p, index }) => ({ index, label: pieceLabel(p, placements[index].side) }));

  const segmentPieces: ColorPiece[] = pieces
    .map((p, index) => ({
      label: pieceLabel(p, placements[index].side),
      segments: p.colorSegments,
      placement: placements[index],
    }))
    .filter((p) => p.segments.length > 0);

  // In the Govee app's order: Color, Scenes, Music, then DIY.
  const subTabs: SubTab[] = [
    {
      id: "color",
      name: "Color",
      icon: <PaletteIcon />,
      panel: (
        <ColorPanel
          color={cfg.color}
          pieces={segmentPieces}
          segmentCount={features.segmentColors}
          onChange={(patch) => onEffectChange("color", patch)}
        />
      ),
    },
    {
      id: "scene",
      name: "Scenes",
      icon: <SparkleIcon />,
      panel: <ScenePanel active={cfg.scene} model={model} onPick={onScenePick} />,
    },
  ];
  if (features.musicPresets.length > 0) {
    subTabs.push({
      id: "music",
      name: "Music",
      icon: <MusicNotesIcon />,
      panel: (
        <MusicPanel
          music={cfg.music}
          pieces={colorPieces}
          playing={cfg.mode === "music"}
          presets={features.musicPresets}
          onChange={(patch, now) => onEffectChange("music", patch, now)}
        />
      ),
    });
  }
  if (features.diyStyles.length > 0) {
    subTabs.push({
      id: "diy",
      name: "DIY",
      icon: <PaintBrushIcon />,
      panel: (
        <DIYPanel
          diy={cfg.diy}
          styles={features.diyStyles}
          onChange={(patch) => onEffectChange("diy", patch)}
        />
      ),
    });
  }

  // Opens on what's playing, else on what was last picked.
  const initial = isDeviceMode(cfg.mode) ? cfg.mode : (cfg.deviceMode ?? "scene");
  const [tab, setTab] = useState<DeviceMode>(initial);
  const shown = subTabs.find((t) => t.id === tab) ?? subTabs[0];

  return (
    <div className="flex flex-col gap-3">
      <p className="text-xs text-muted">{playing(cfg, features)}</p>
      {subTabs.length > 1 && (
        <ToggleButtonGroup
          disallowEmptySelection
          fullWidth
          aria-label="Device effects"
          selectedKeys={[shown.id]}
          selectionMode="single"
          size="sm"
          onSelectionChange={(keys) => {
            const [k] = keys;
            if (k) setTab(k as DeviceMode);
          }}
        >
          {subTabs.map((t, i) => (
            <ToggleButton className="gap-1.5" id={t.id} key={t.id}>
              {i > 0 && <ToggleButtonGroup.Separator />}
              {t.icon}
              {t.name}
            </ToggleButton>
          ))}
        </ToggleButtonGroup>
      )}
      {shown.panel}
    </div>
  );
}

/** One line on what the lights are playing. */
function playing(cfg: AppConfig, features: Features): string {
  switch (cfg.mode) {
    case "scene":
      return `Playing: ${cfg.scene?.name ?? "a scene"}`;
    case "color":
      return cfg.color.segments.length > 1 ? "Playing: Color · per segment" : "Playing: Color";
    case "diy": {
      const names = cfg.diy.effects.map(
        (e) => features.diyStyles.find((s) => s.name === e)?.label ?? e,
      );
      return `Playing: DIY · ${names.join(", then ")}`;
    }
    case "music": {
      const p = features.musicPresets.find((p) => p.name === cfg.music.preset);
      return `Playing: Music · ${p?.label ?? cfg.music.preset}`;
    }
    default:
      return "Nothing playing: the lights keep showing what they had. Pick something below.";
  }
}
