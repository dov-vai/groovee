import { MonitorIcon, PowerIcon, SparkleIcon, WaveformIcon } from "@phosphor-icons/react";
import { Card, Tabs } from "@heroui/react";
import type { AppConfig, AudioConfig, Mode, SceneConfig, VideoConfig } from "../config";
import { AudioPanel } from "./AudioPanel";
import { ScenePanel } from "./ScenePanel";
import { VideoPanel } from "./VideoPanel";

// What drives the lights, and the settings for it, as one card: choosing a
// source and tuning it is a single decision, so the tabs and their settings sit
// in the same container rather than floating apart.

export function SyncCard({
  cfg,
  onModeChange,
  onVideoChange,
  onAudioChange,
  onScenePick,
}: {
  cfg: AppConfig;
  onModeChange: (m: Mode) => void;
  onVideoChange: (patch: Partial<VideoConfig>) => void;
  onAudioChange: (patch: Partial<AudioConfig>) => void;
  onScenePick: (scene: SceneConfig) => Promise<void>;
}) {
  return (
    <Card className="mb-3.5 p-4">
      <Tabs selectedKey={cfg.mode} onSelectionChange={(k) => onModeChange(k as Mode)}>
        {/* No Tabs.ListContainer: it exists to scroll an overflowing tab list
            and always renders its two chevrons, which read as "there are more
            tabs" — there are exactly four, and they always fit. */}
        <Tabs.List aria-label="What drives the lights" className="grid grid-cols-4">
          <ModeTab icon={<PowerIcon size="1.4em" />} id="off" name="Off" />
          <ModeTab icon={<MonitorIcon size="1.4em" />} id="video" name="Video" />
          <ModeTab icon={<WaveformIcon size="1.4em" />} id="audio" name="Audio" />
          <ModeTab icon={<SparkleIcon size="1.4em" />} id="scene" name="Scenes" />
        </Tabs.List>

        <Tabs.Panel className="pt-4" id="off">
          <p className="py-6 text-center text-sm text-muted">
            The lights stay as they are. Pick Video or Audio to start syncing, or a scene.
          </p>
        </Tabs.Panel>
        <Tabs.Panel className="pt-4" id="video">
          <VideoPanel video={cfg.video} onChange={onVideoChange} />
        </Tabs.Panel>
        <Tabs.Panel className="pt-4" id="audio">
          <AudioPanel audio={cfg.audio} onChange={onAudioChange} />
        </Tabs.Panel>
        <Tabs.Panel className="pt-4" id="scene">
          <ScenePanel active={cfg.scene} model={cfg.device.model} onPick={onScenePick} />
        </Tabs.Panel>
      </Tabs>
    </Card>
  );
}

// Icon beside the label, not above it: stacked, the pair overflows the h-8
// HeroUI fixes a tab at and can't centre in it. A row fits, so the base tab
// styles do the whole job and this only adds the gap.
const ModeTab = ({ id, name, icon }: { id: Mode; name: string; icon: React.ReactNode }) => (
  <Tabs.Tab className="gap-2 text-xs font-semibold" id={id}>
    {icon}
    {name}
    <Tabs.Indicator />
  </Tabs.Tab>
);
