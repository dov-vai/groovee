import { LightbulbIcon, MonitorIcon, WaveformIcon } from "@phosphor-icons/react";
import { Card, Tabs } from "@heroui/react";
import {
  type AppConfig,
  type AudioConfig,
  type EffectChange,
  type Mode,
  type SceneConfig,
  type VideoConfig,
} from "../config";
import { AudioPanel } from "./AudioPanel";
import { DevicePanel } from "./DevicePanel";
import { VideoPanel } from "./VideoPanel";

/** The card's tabs: groovee streams (Video, Audio), or the device plays its own
 *  effects (Device, which also holds "nothing playing"). */
type CardTab = "video" | "audio" | "device";

// What drives the lights, and the settings for it, as one card: choosing a
// source and tuning it is a single decision, so the tabs and their settings sit
// in the same container rather than floating apart.

export function SyncCard({
  cfg,
  onModeChange,
  onVideoChange,
  onAudioChange,
  onScenePick,
  onEffectChange,
}: {
  cfg: AppConfig;
  onModeChange: (m: Mode) => void;
  onVideoChange: (patch: Partial<VideoConfig>) => void;
  onAudioChange: (patch: Partial<AudioConfig>) => void;
  onScenePick: (scene: SceneConfig) => Promise<void>;
  onEffectChange: EffectChange;
}) {
  const tab: CardTab = cfg.mode === "video" || cfg.mode === "audio" ? cfg.mode : "device";
  const select = (next: CardTab) => {
    if (next === tab) return;
    // Back on the Device tab, the effect last picked there plays again. The
    // bars go back to it by themselves once streaming ends anyway, so this
    // keeps the window in step with them (and re-sends it, in case the Govee
    // app changed it meanwhile). Nothing picked yet: off.
    onModeChange(next === "device" ? (cfg.deviceMode ?? "off") : next);
  };
  return (
    <Card className="mb-3.5 p-4">
      <Tabs selectedKey={tab} onSelectionChange={(k) => select(k as CardTab)}>
        {/* No Tabs.ListContainer: it exists to scroll an overflowing tab list
            and always renders its two chevrons, which read as "there are more
            tabs" — there are exactly three, and they always fit. */}
        <Tabs.List aria-label="What drives the lights" className="grid grid-cols-3">
          <ModeTab icon={<MonitorIcon size="1.4em" />} id="video" name="Video" />
          <ModeTab icon={<WaveformIcon size="1.4em" />} id="audio" name="Audio" />
          <ModeTab icon={<LightbulbIcon size="1.4em" />} id="device" name="Device" />
        </Tabs.List>

        <Tabs.Panel className="pt-4" id="video">
          <VideoPanel video={cfg.video} onChange={onVideoChange} />
        </Tabs.Panel>
        <Tabs.Panel className="pt-4" id="audio">
          <AudioPanel audio={cfg.audio} onChange={onAudioChange} />
        </Tabs.Panel>
        <Tabs.Panel className="pt-4" id="device">
          <DevicePanel cfg={cfg} onEffectChange={onEffectChange} onScenePick={onScenePick} />
        </Tabs.Panel>
      </Tabs>
    </Card>
  );
}

// Icon beside the label, not above it: stacked, the pair overflows the h-8
// HeroUI fixes a tab at and can't centre in it. A row fits, so the base tab
// styles do the whole job and this only adds the gap.
const ModeTab = ({ id, name, icon }: { id: CardTab; name: string; icon: React.ReactNode }) => (
  <Tabs.Tab className="gap-2 text-xs font-semibold" id={id}>
    {icon}
    {name}
    <Tabs.Indicator />
  </Tabs.Tab>
);
