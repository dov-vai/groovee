import { SparkleIcon } from "@phosphor-icons/react";
import { ToggleButton, ToggleButtonGroup } from "@heroui/react";
import { type ReactNode, useState } from "react";
import { type AppConfig, type DeviceMode, isDeviceMode, type SceneConfig } from "../config";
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

export function DevicePanel({
  cfg,
  onScenePick,
}: {
  cfg: AppConfig;
  onScenePick: (scene: SceneConfig) => Promise<void>;
}) {
  const subTabs: SubTab[] = [
    {
      id: "scene",
      name: "Scenes",
      icon: <SparkleIcon />,
      panel: <ScenePanel active={cfg.scene} model={cfg.device.model} onPick={onScenePick} />,
    },
  ];

  // Opens on what's playing, else on what was last picked.
  const initial = isDeviceMode(cfg.mode) ? cfg.mode : (cfg.deviceMode ?? "scene");
  const [tab, setTab] = useState<DeviceMode>(initial);
  const shown = subTabs.find((t) => t.id === tab) ?? subTabs[0];

  return (
    <div className="flex flex-col gap-3">
      <p className="text-xs text-muted">{playing(cfg)}</p>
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
function playing(cfg: AppConfig): string {
  switch (cfg.mode) {
    case "scene":
      return `Playing: ${cfg.scene?.name ?? "a scene"}`;
    default:
      return "Nothing playing: the lights keep showing what they had. Pick something below.";
  }
}
