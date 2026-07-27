import { useCallback, useEffect, useState } from "react";
import { loadConfig, quit, saveConfig, type Device } from "./api";
import type { AppConfig, LayoutConfig, Mode } from "./config";
import { useBrightness } from "./hooks/useBrightness";
import { useZoom } from "./hooks/useZoom";
import { ActionBar, type Status } from "./components/ActionBar";
import { AdvancedCard } from "./components/AdvancedCard";
import { AudioPanel } from "./components/AudioPanel";
import { DeviceCard } from "./components/DeviceCard";
import { ModeTabs } from "./components/ModeTabs";
import { TopBar } from "./components/TopBar";
import { VideoPanel } from "./components/VideoPanel";

// App owns the config being edited: panels get their branch of it plus a change
// handler, and hand back a partial. Nothing is written to disk until Save, which
// is the single commit point for the whole window (brightness included).

/** The config branches a panel can patch. */
type Section = "device" | "video" | "audio" | "session";

export default function App() {
  const zoom = useZoom();
  const brightness = useBrightness();
  const [cfg, setCfg] = useState<AppConfig | null>(null);
  const [status, setStatus] = useState<Status | null>(null);
  const [error, setError] = useState("");
  const [advancedOpen, setAdvancedOpen] = useState(false);

  useEffect(() => {
    loadConfig()
      .then(setCfg)
      .catch((e) => setError(`Loading config failed: ${e}`));
  }, []);

  // Surface fatal errors at the top of the window instead of leaving a silently
  // dead UI (which is what an unhandled exception looks like otherwise).
  useEffect(() => {
    const onError = (e: ErrorEvent) => setError(`Error: ${e.message}`);
    const onRejection = (e: PromiseRejectionEvent) => setError(`Error: ${e.reason}`);
    window.addEventListener("error", onError);
    window.addEventListener("unhandledrejection", onRejection);
    return () => {
      window.removeEventListener("error", onError);
      window.removeEventListener("unhandledrejection", onRejection);
    };
  }, []);

  const patch = useCallback(
    <K extends Section>(key: K, values: Partial<AppConfig[K]>) =>
      setCfg((c) => c && { ...c, [key]: { ...c[key], ...values } }),
    [],
  );
  // A pick fills both fields, but a device that reports no model shouldn't wipe a
  // hand-entered one.
  const setDevice = useCallback(
    (d: Device) =>
      setCfg((c) => c && { ...c, device: { ip: d.IP, model: d.Model || c.device.model } }),
    [],
  );
  const openAdvanced = useCallback(() => setAdvancedOpen(true), []);

  const save = async (): Promise<boolean> => {
    if (!cfg) return false;
    if (cfg.mode !== "off" && !cfg.device.ip) {
      setStatus({ text: "Pick a device first (or set an IP)." });
      return false;
    }
    try {
      await saveConfig(cfg);
      await brightness.send(cfg.device.ip); // one-off device command, applied with the config
      setStatus({ text: "Saved", ok: true });
      return true;
    } catch (e) {
      setStatus({ text: `Error: ${e}` });
      return false;
    }
  };

  return (
    <div className="wrap">
      {error && <div className="errbar">{error}</div>}
      <TopBar {...zoom} />

      {cfg && (
        <>
          <DeviceCard
            device={cfg.device}
            brightness={brightness}
            onPick={setDevice}
            onNoDevices={openAdvanced}
          />

          <AdvancedCard
            open={advancedOpen}
            onOpenChange={setAdvancedOpen}
            device={cfg.device}
            onDeviceChange={(p) => patch("device", p)}
            session={cfg.session}
            onSessionChange={(p) => patch("session", p)}
            layout={cfg.layout}
            onLayoutChange={(layout: LayoutConfig | undefined) =>
              setCfg((c) => c && { ...c, layout })
            }
          />

          <ModeTabs mode={cfg.mode} onChange={(mode: Mode) => setCfg((c) => c && { ...c, mode })} />

          {cfg.mode === "off" && (
            <section className="card">
              <p className="muted center">
                Syncing is off. Pick <b>Video</b> or <b>Audio</b> above.
              </p>
            </section>
          )}
          {cfg.mode === "video" && (
            <VideoPanel video={cfg.video} onChange={(p) => patch("video", p)} />
          )}
          {cfg.mode === "audio" && (
            <AudioPanel audio={cfg.audio} onChange={(p) => patch("audio", p)} />
          )}

          <ActionBar
            status={status}
            onSave={() => void save()}
            onSaveAndClose={() => void save().then((ok) => {
              if (ok) void quit();
            })}
          />
        </>
      )}
    </div>
  );
}
