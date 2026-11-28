import { LightbulbIcon, MonitorIcon, WaveformIcon } from "@phosphor-icons/react";
import { Card, Tabs } from "@heroui/react";
import {
  type AudioConfig,
  type CaptureConfig,
  type DeviceSettings,
  type EffectChange,
  type Mode,
  type SceneConfig,
  type VideoConfig,
} from "../config";
import { AudioPanel } from "./AudioPanel";
import { DevicePanel } from "./DevicePanel";
import { AutoHeight } from "./ui";
import { VideoPanel } from "./VideoPanel";

/** The card's tabs: groovee streams (Video, Audio), or the device plays its own
 *  effects (Device, which also holds "nothing playing"). */
type CardTab = "video" | "audio" | "device";

// What drives the lights, and the settings for it, as one card: choosing a
// source and tuning it is a single decision, so the tabs and their settings sit
// in the same container rather than floating apart.

export function SyncCard({
  cfg,
  capture,
  onModeChange,
  onVideoChange,
  onAudioChange,
  onAudioSourceChange,
  onMonitorCleared,
  onScenePick,
  onEffectChange,
}: {
  /** The selected device's settings. */
  cfg: DeviceSettings;
  /** What all devices share. */
  capture: CaptureConfig;
  onModeChange: (m: Mode) => void;
  onVideoChange: (patch: Partial<VideoConfig>) => void;
  onAudioChange: (patch: Partial<AudioConfig>) => void;
  onAudioSourceChange: (source: string) => void;
  onMonitorCleared: () => void;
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
  // Folder tabs: the three sit on top of the card and the selected one is
  // the card's own colour, joined to it, so the card reads as that tab's
  // page. The tab bars inside it (effects, scene categories) stay ordinary
  // segmented tabs, so the two levels don't look alike.
  return (
    <Tabs className="mb-3.5 gap-0" selectedKey={tab} onSelectionChange={(k) => select(k as CardTab)}>
      {/* No Tabs.ListContainer: it exists to scroll an overflowing tab list
          and always renders its two chevrons, which read as "there are more
          tabs" — there are exactly three, and they always fit. */}
      {/* p-0: HeroUI pads a tab list 4 px all round, which would leave a gap
          under the tabs and inset them from the card's edges. */}
      <Tabs.List aria-label="What drives the lights" className="grid w-full grid-cols-3 gap-1 p-0">
        <ModeTab icon={<MonitorIcon size="1.4em" />} id="video" name="Video" />
        <ModeTab icon={<WaveformIcon size="1.4em" />} id="audio" name="Audio" />
        <ModeTab icon={<LightbulbIcon size="1.4em" />} id="device" name="Device" />
      </Tabs.List>

      {/* Square on top, where the tabs meet it. */}
      <Card className="rounded-t-none p-4">
        {/* Eases every height change in here: tabs, sub-tabs, categories. */}
        <AutoHeight>
          <Tabs.Panel id="video">
            <VideoPanel video={cfg.video} onChange={onVideoChange} onMonitorCleared={onMonitorCleared} />
          </Tabs.Panel>
          <Tabs.Panel id="audio">
            <AudioPanel
              audio={cfg.audio}
              source={capture.audioSource}
              onChange={onAudioChange}
              onSourceChange={onAudioSourceChange}
            />
          </Tabs.Panel>
          <Tabs.Panel id="device">
            <DevicePanel cfg={cfg} onEffectChange={onEffectChange} onScenePick={onScenePick} />
          </Tabs.Panel>
        </AutoHeight>
      </Card>
    </Tabs>
  );
}

// A folder tab: rounded on top only, the card's colour when selected, a
// dimmer shade of it otherwise. No Tabs.Indicator: the sliding pill is what
// the inner, segmented tab bars use.
const ModeTab = ({ id, name, icon }: { id: CardTab; name: string; icon: React.ReactNode }) => (
  <Tabs.Tab
    className="h-10 gap-2 rounded-t-2xl rounded-b-none bg-surface/40 text-xs font-semibold hover:bg-surface/70 data-[selected=true]:bg-surface"
    id={id}
  >
    {icon}
    {name}
  </Tabs.Tab>
);
