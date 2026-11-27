import { useCallback, useEffect, useRef, useState } from "react";
import { PowerIcon, SunIcon } from "@phosphor-icons/react";
import { Alert, Button, Card, Spinner } from "@heroui/react";
import { loadConfig, onClosing, onConfigChanged, quit, saveConfig, type Device } from "./api";
import type { AppConfig, DeviceAddress, DeviceConfig, LayoutConfig, Mode } from "./config";
import { useAutoSave } from "./hooks/useAutoSave";
import { useBrightness } from "./hooks/useBrightness";
import { usePower } from "./hooks/usePower";
import { useDiscovery } from "./hooks/useDiscovery";
import { useZoom } from "./hooks/useZoom";
import { ConnectScreen } from "./components/ConnectScreen";
import { DevicePicker } from "./components/DevicePicker";
import { SetupCard } from "./components/SetupCard";
import { SaveStatus } from "./components/SaveStatus";
import { SettingsModal } from "./components/SettingsModal";
import { SliderRow } from "./components/ui";
import { SyncCard } from "./components/SyncCard";
import { TopBar } from "./components/TopBar";

// App owns the config being edited: panels get their branch of it plus a change
// handler, and hand back a partial. Every change saves itself shortly after it
// settles (hooks/useAutoSave), and the daemon applies it to the running sync
// without a restart where it can.
//
// Brightness is the exception, and deliberately so: it isn't config, it's a
// command the bars remember themselves, so it applies as you drag — the same
// way the tray's scroll-to-dim does. See hooks/useBrightness.
//
// Discovery lives here rather than in the picker because two screens show the
// same results — the connect screen and the header popover — and the window
// should only scan once when it opens.

/** The config branches a panel can patch. */
type Section = "device" | "video" | "audio" | "session";

// Pointing at a device keeps where its pieces were placed when the model is the
// same (a re-pick, or a new address after DHCP); a different model has
// different pieces, so it starts from their defaults.
const moveTo = (cur: DeviceConfig, ip: string, model: string): DeviceConfig => ({
  ip,
  model,
  placement: sameModel(model, cur.model) ? cur.placement : [],
});

// Models compare the way the Go side matches them: "h6046" typed by hand is
// the same device as the "H6046" discovery reports.
const sameModel = (a: string, b: string) => a.trim().toUpperCase() === b.trim().toUpperCase();

export default function App() {
  const zoom = useZoom();
  const { devices, error: scanError, scanning, scan } = useDiscovery();
  const [cfg, setCfg] = useState<AppConfig | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    loadConfig()
      .then(setCfg)
      .catch((e) => setError(`Loading config failed: ${e}`));
  }, []);

  // Surface fatal errors at the top of the window instead of leaving a silently
  // dead UI (which is what an unhandled exception looks like otherwise).
  useEffect(() => {
    const onError = (e: ErrorEvent) => setError(e.message);
    const onRejection = (e: PromiseRejectionEvent) => setError(String(e.reason));
    window.addEventListener("error", onError);
    window.addEventListener("unhandledrejection", onRejection);
    return () => {
      window.removeEventListener("error", onError);
      window.removeEventListener("unhandledrejection", onRejection);
    };
  }, []);

  const targetIp = cfg?.device.ip ?? "";
  const brightness = useBrightness(targetIp);
  const power = usePower(targetIp);
  const lightsOn = power.on ?? true; // shown on until read
  // Both reads bind :4002, so one after the other, never at once.
  const syncLights = useCallback(
    async (ip: string) => {
      await brightness.syncFromDevice(ip);
      await power.syncFromDevice(ip);
    },
    [brightness.syncFromDevice, power.syncFromDevice],
  );

  const patch = useCallback(
    <K extends Section>(key: K, values: Partial<AppConfig[K]>) =>
      setCfg((c) => c && { ...c, [key]: { ...c[key], ...values } }),
    [],
  );
  // A pick fills both fields, but a device that reports no model shouldn't wipe a
  // hand-entered one.
  const setDevice = useCallback(
    (d: Device) =>
      setCfg((c) => c && { ...c, device: moveTo(c.device, d.IP, d.Model || c.device.model) }),
    [],
  );

  const rescan = useCallback(async () => {
    const found = await scan();
    // Auto-select when there's exactly one device and none is chosen yet, so the
    // highlight always reflects real state (no "looks selected but isn't").
    setCfg((c) =>
      !c || c.device.ip || found.length !== 1
        ? c
        : { ...c, device: moveTo(c.device, found[0].IP, found[0].Model || c.device.model) },
    );
  }, [scan]);

  // Scan once, when the window opens; after that it's the Scan button's job.
  const scanOnOpen = useRef(rescan);
  useEffect(() => {
    void scanOnOpen.current();
  }, []);

  // Show what the bars are actually set to, not what this window last sent.
  // Every route to a new device lands here — auto-select, a pick, a typed
  // address — so the read happens once, where the target settles.
  //
  // Waiting out the scan is the point: reading the level needs :4002, and
  // discovery holds it. Firing while a scan is in flight gets a failed read and
  // leaves the stale cached value on screen — which is what you see after
  // dimming from the tray and reopening this window.
  useEffect(() => {
    if (targetIp && !scanning) void syncLights(targetIp);
  }, [targetIp, scanning, syncLights]);

  // Brightness lives on the device, not in the config file, so a change made
  // elsewhere (the tray, the Govee app) never announces itself. Re-read it when
  // the window gets focus again: coming back to the window is when it matters.
  useEffect(() => {
    const refresh = () => {
      if (targetIp && !scanning) void syncLights(targetIp);
    };
    window.addEventListener("focus", refresh);
    return () => window.removeEventListener("focus", refresh);
  }, [targetIp, scanning, syncLights]);

  const selectDevice = useCallback(
    (ip: string) => {
      const d = devices.find((x) => x.IP === ip);
      if (d) setDevice(d);
    },
    [devices, setDevice],
  );

  const save = useCallback(async (next: AppConfig) => {
    if (next.mode === "scene" && !next.scene) {
      setError("Pick a scene first, or choose another mode.");
      return false;
    }
    try {
      await saveConfig(next);
      setError("");
      return true;
    } catch (e) {
      setError(`Saving failed: ${e}`);
      return false;
    }
  }, []);
  const autoSave = useAutoSave(cfg, save);
  const saveNow = useCallback(() => void autoSave.flush(), [autoSave.flush]);

  // Someone else changed the file (the tray switched mode, the daemon stored the
  // monitor token): show their version, or our next auto-save would undo it.
  // An edit of ours still waiting to be written is dropped in favor of theirs.
  useEffect(
    () =>
      onConfigChanged((next) => {
        autoSave.adopt(next);
        setCfg(next);
      }),
    [autoSave.adopt],
  );

  // Closing waits for this: write whatever hasn't been written yet, then go.
  useEffect(
    () =>
      onClosing(() => {
        void autoSave.flush().finally(() => void quit());
      }),
    [autoSave.flush],
  );

  const discovery = { devices, error: scanError, scanning };
  const deviceProps = cfg && {
    device: cfg.device,
    discovery,
    onSelect: selectDevice,
    onManualChange: (d: DeviceAddress) =>
      setCfg((c) => c && { ...c, device: moveTo(c.device, d.ip, d.model) }),
    onRescan: () => void rescan(),
  };
  // Everything below only means something once there's a light to send it to.
  const connected = !!cfg?.device.ip;

  return (
    <div className="mx-auto max-w-2xl px-5 pt-5 pb-8">
      {error && (
        <Alert className="mb-4" status="danger">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Title>Something went wrong</Alert.Title>
            <Alert.Description className="break-words whitespace-pre-wrap">
              {error}
            </Alert.Description>
          </Alert.Content>
        </Alert>
      )}

      {connected && <SaveStatus status={autoSave.status} onSaveNow={saveNow} />}

      <TopBar
        device={connected && deviceProps && <DevicePicker {...deviceProps} />}
        actions={
          cfg && (
            <>
              <SettingsModal
                layout={cfg.layout}
                session={cfg.session}
                onLayoutChange={(layout: LayoutConfig | undefined) =>
                  setCfg((c) => c && { ...c, layout })
                }
                onSessionChange={(p) => patch("session", p)}
                {...zoom}
              />
            </>
          )
        }
      />

      {!cfg ? (
        !error && (
          <div className="flex items-center gap-3 py-10 text-sm text-muted">
            <Spinner size="sm" /> Loading your settings…
          </div>
        )
      ) : !connected ? (
        deviceProps && <ConnectScreen {...deviceProps} />
      ) : (
        <>
          <SetupCard
            device={cfg.device}
            layout={cfg.layout}
            onPlacementChange={(placement) => patch("device", { placement })}
          />

          <Card className="mb-3.5 flex-row items-center gap-3 px-4 py-2.5">
            {/* The whole device: off parks what plays (keeping the mode) and
                on resumes it. Unknown until read: shown on. */}
            <Button
              isIconOnly
              aria-label={lightsOn ? "Turn the lights off" : "Turn the lights on"}
              aria-pressed={lightsOn}
              className="rounded-full"
              size="sm"
              variant={lightsOn ? "primary" : "outline"}
              // A pending edit is written first: landing after the switch,
              // it would count as picking something and switch them back on.
              onPress={() => void autoSave.flush().finally(() => power.set(!lightsOn))}
            >
              <PowerIcon weight="bold" />
            </Button>
            <div className="min-w-0 flex-1">
              <SliderRow
                unit="%"
                icon={<SunIcon />}
                label="Brightness"
                max={100}
                min={1}
                step={1}
                value={brightness.percent}
                onChange={brightness.set}
              />
            </div>
          </Card>

          <SyncCard
            cfg={cfg}
            onAudioChange={(p) => patch("audio", p)}
            onModeChange={(mode: Mode) => setCfg((c) => c && { ...c, mode })}
            onVideoChange={(p) => patch("video", p)}
            onEffectChange={(key, values, playNow) => {
              // Editing an effect plays it; a pick is written at once, a drag
              // through auto-save's usual pause.
              const play = (c: AppConfig): AppConfig => ({
                ...c,
                mode: key,
                deviceMode: key,
                [key]: { ...c[key], ...values },
              });
              if (playNow) {
                const next = play(cfg);
                setCfg(next);
                // Picking again what's already picked changes nothing on disk;
                // with the lights switched off it still means "play this".
                void autoSave.flush(next).then(() => power.on === false && power.set(true));
              } else {
                setCfg((c) => c && play(c));
              }
            }}
            onScenePick={async (scene) => {
              // Played at once: written now rather than after the usual pause.
              const next: AppConfig = { ...cfg, mode: "scene", deviceMode: "scene", scene };
              setCfg(next);
              await autoSave.flush(next);
              if (power.on === false) power.set(true); // see onEffectChange
            }}
          />
        </>
      )}
    </div>
  );
}
