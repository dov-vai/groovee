import { MonitorIcon, PowerIcon, WaveformIcon } from "@phosphor-icons/react";
import { Card, Tabs } from "@heroui/react";
import type { AppConfig, AudioConfig, Mode, VideoConfig } from "../config";
import { AudioPanel } from "./AudioPanel";
import { VideoPanel } from "./VideoPanel";

// What drives the lights, and the settings for it, as one card: choosing a
// source and tuning it is a single decision, so the tabs and their settings sit
// in the same container rather than floating apart.

export function SyncCard({
  cfg,
  onModeChange,
  onVideoChange,
  onAudioChange,
}: {
  cfg: AppConfig;
  onModeChange: (m: Mode) => void;
  onVideoChange: (patch: Partial<VideoConfig>) => void;
  onAudioChange: (patch: Partial<AudioConfig>) => void;
}) {
  return (
    <Card className="mb-3.5 p-4">
      <Tabs selectedKey={cfg.mode} onSelectionChange={(k) => onModeChange(k as Mode)}>
        {/* No Tabs.ListContainer: it exists to scroll an overflowing tab list
            and always renders its two chevrons, which read as "there are more
            tabs" — there are exactly three, and they always fit. */}
        <Tabs.List aria-label="What drives the lights" className="grid grid-cols-3">
          <ModeTab icon={<PowerIcon size="1.4em" />} id="off" name="Off" />
          <ModeTab icon={<MonitorIcon size="1.4em" />} id="video" name="Video" />
          <ModeTab icon={<WaveformIcon size="1.4em" />} id="audio" name="Audio" />
        </Tabs.List>

        <Tabs.Panel className="pt-4" id="off">
          <p className="py-6 text-center text-sm text-muted">
            The lights stay as they are. Pick Video or Audio to start syncing.
          </p>
        </Tabs.Panel>
        <Tabs.Panel className="pt-4" id="video">
          <VideoPanel video={cfg.video} onChange={onVideoChange} />
        </Tabs.Panel>
        <Tabs.Panel className="pt-4" id="audio">
          <AudioPanel audio={cfg.audio} onChange={onAudioChange} />
        </Tabs.Panel>
      </Tabs>
    </Card>
  );
}

const ModeTab = ({ id, name, icon }: { id: Mode; name: string; icon: React.ReactNode }) => (
  <Tabs.Tab className="flex-col items-center justify-center gap-1.5 py-2.5 text-center text-xs font-semibold" id={id}>
    {icon}
    {name}
    <Tabs.Indicator />
  </Tabs.Tab>
);
