import { MonitorIcon, PowerIcon, WaveformIcon, type Icon as PhosphorIcon } from "@phosphor-icons/react";
import type { Mode } from "../config";
import { cx } from "./ui";

const MODES: { key: Mode; name: string; Icon: PhosphorIcon }[] = [
  { key: "off", name: "Off", Icon: PowerIcon },
  { key: "video", name: "Video", Icon: MonitorIcon },
  { key: "audio", name: "Audio", Icon: WaveformIcon },
];

export function ModeTabs({ mode, onChange }: { mode: Mode; onChange: (m: Mode) => void }) {
  return (
    <div className="seg" role="tablist">
      {MODES.map(({ key, name, Icon }) => (
        <button
          key={key}
          role="tab"
          aria-selected={mode === key}
          className={cx("seg-btn", mode === key && "active")}
          onClick={() => onChange(key)}
        >
          <Icon />
          <span>{name}</span>
        </button>
      ))}
    </div>
  );
}
