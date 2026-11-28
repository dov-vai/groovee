import { useCallback, useEffect, useRef, useState } from "react";
import { PowerIcon, SunIcon } from "@phosphor-icons/react";
import { Alert, Button, Card, Spinner } from "@heroui/react";
import {
  defaultDevice,
  loadConfig,
  onClosing,
  onConfigChanged,
  quit,
  saveConfig,
} from "./api";
import type { AppConfig, DeviceAddress, DeviceSettings, LayoutConfig, Mode } from "./config";
import { useAutoSave } from "./hooks/useAutoSave";
import { useBrightness } from "./hooks/useBrightness";
import { usePower, usePowers } from "./hooks/usePower";
import { useDiscovery } from "./hooks/useDiscovery";
import { useZoom } from "./hooks/useZoom";
import { ConnectScreen } from "./components/ConnectScreen";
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
// Discovery lives here rather than in the lists because two screens show the
// same results — the connect screen and Your setup's Add popover — and the window
// should only scan once when it opens.

/** The branches of a device's settings a panel can patch. */
type Section = "video" | "audio";

/** Where the window remembers which device it was editing, for the next time it
 *  opens. */
const SELECTED_KEY = "groovee.selected";

const rememberedIp = () => {
  try {
    return localStorage.getItem(SELECTED_KEY) ?? "";
  } catch {
    return "";
  }
};

/** The device being edited: the chosen one while it's in the setup, else the
 *  first (which is also what a device that vanished from the config falls back
 *  to). */
const selectedDevice = (cfg: AppConfig | null, ip: string): DeviceSettings | undefined =>
  cfg?.devices.find((d) => d.ip === ip) ?? cfg?.devices[0];

/** cfg with the device at ip rewritten. */
const editDevice = (
  cfg: AppConfig,
  ip: string,
  edit: (d: DeviceSettings) => DeviceSettings,
): AppConfig => ({ ...cfg, devices: cfg.devices.map((d) => (d.ip === ip ? edit(d) : d)) });

// Pointing at a device keeps where its pieces were placed when the model is the
// same (a re-pick, or a new address after DHCP); a different model has
// different pieces, so it starts from their defaults.
const moveTo = (cur: DeviceSettings, ip: string, model: string): DeviceSettings => ({
  ...cur,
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
  const [chosenIp, setChosenIp] = useState(rememberedIp);
  const selected = selectedDevice(cfg, chosenIp);
  const selectedIp = selected?.ip ?? "";
  // Read by async work that outlives a render (a rescan adding a device).
  const cfgRef = useRef(cfg);
  cfgRef.current = cfg;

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

  // The remembered device follows what is actually selected, so a fallback to
  // the first one (the chosen one left the config) sticks too.
  useEffect(() => {
    if (!selectedIp) return;
    try {
      localStorage.setItem(SELECTED_KEY, selectedIp);
    } catch {
      // not remembered; the first device is selected next time
    }
  }, [selectedIp]);

  const targetIp = selectedIp;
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

  // Everything below edits the selected device.
  const editSelected = useCallback(
    (edit: (d: DeviceSettings) => DeviceSettings) =>
      setCfg((c) => c && editDevice(c, selectedIp, edit)),
    [selectedIp],
  );
  const patchDevice = useCallback(
    <K extends Section>(key: K, values: Partial<DeviceSettings[K]>) =>
      editSelected((d) => ({ ...d, [key]: { ...d[key], ...values } })),
    [editSelected],
  );

  // A device new to the setup starts from the daemon's defaults and is
  // selected; one already in it is just selected.
  const addDevice = useCallback(async (ip: string, model: string) => {
    const added = await defaultDevice(ip, model);
    setCfg((c) =>
      !c || c.devices.some((d) => d.ip === ip) ? c : { ...c, devices: [...c.devices, added] },
    );
    setChosenIp(ip);
  }, []);
  // Typing an address changes where a device is; a device already at that
  // address is left as it is rather than duplicated. The selection follows
  // the device only if it was the selected one: a device's menu can be opened
  // without selecting it.
  const changeAddress = useCallback(
    (from: string, d: DeviceAddress) => {
      const wasSelected = (cur: string) => selectedDevice(cfgRef.current, cur)?.ip === from;
      if (d.ip !== from && cfgRef.current?.devices.some((x) => x.ip === d.ip)) {
        setChosenIp((cur) => (wasSelected(cur) ? d.ip : cur));
        return;
      }
      setChosenIp((cur) => (wasSelected(cur) ? d.ip : cur));
      setCfg((c) => c && editDevice(c, from, (cur) => moveTo(cur, d.ip, d.model)));
    },
    [],
  );

  const renameDevice = useCallback(
    (ip: string, name: string) =>
      setCfg((c) => c && editDevice(c, ip, (d) => ({ ...d, name: name || undefined }))),
    [],
  );

  // The daemon stops what the removed device was doing (its onExit) when it
  // sees the config change. The selection moves on only if it was the one removed.
  const removeDevice = useCallback((ip: string) => {
    const rest = cfgRef.current?.devices.filter((d) => d.ip !== ip) ?? [];
    setCfg((c) => c && { ...c, devices: c.devices.filter((d) => d.ip !== ip) });
    setChosenIp((cur) => (cur === ip ? (rest[0]?.ip ?? "") : cur));
  }, []);

  const rescan = useCallback(async () => {
    const found = await scan();
    // Auto-select when there's exactly one device and the setup is empty, so
    // the highlight always reflects real state (no "looks selected but isn't").
    if (found.length === 1 && !cfgRef.current?.devices.length) {
      await addDevice(found[0].IP, found[0].Model);
    }
  }, [scan, addDevice]);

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

  const save = useCallback(async (next: AppConfig) => {
    if (next.devices.some((d) => d.mode === "scene" && !d.scene)) {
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
  const onRescan = () => void rescan();
  const powers = usePowers(
    cfg?.devices.map((d) => d.ip) ?? [],
    !scanning,
  );
  // Everything below only means something once there's a light to send it to.
  const connected = !!selected?.ip;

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
        actions={
          cfg && (
            <>
              <SettingsModal
                device={selected}
                session={cfg.session}
                onLayoutChange={(layout: LayoutConfig | undefined) =>
                  editSelected((d) => ({ ...d, layout }))
                }
                onSessionChange={(p) => setCfg((c) => c && { ...c, session: { ...c.session, ...p } })}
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
      ) : !selected?.ip ? (
        <ConnectScreen discovery={discovery} onAdd={addDevice} onRescan={onRescan} />
      ) : (
        <>
          <SetupCard
            devices={cfg.devices}
            discovery={discovery}
            powers={powers}
            selectedIp={selected.ip}
            onAdd={addDevice}
            onChangeAddress={changeAddress}
            onPlacementChange={(ip, placement) =>
              setCfg((c) => c && editDevice(c, ip, (d) => ({ ...d, placement })))
            }
            onRemove={removeDevice}
            onRename={renameDevice}
            onRescan={onRescan}
            onSelect={setChosenIp}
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
            cfg={selected}
            capture={cfg.capture}
            onAudioChange={(p) => patchDevice("audio", p)}
            onAudioSourceChange={(audioSource) =>
              setCfg((c) => c && { ...c, capture: { ...c.capture, audioSource } })
            }
            onModeChange={(mode: Mode) => editSelected((d) => ({ ...d, mode }))}
            onMonitorCleared={() =>
              setCfg((c) => c && { ...c, capture: { ...c.capture, restoreToken: undefined } })
            }
            onVideoChange={(p) => patchDevice("video", p)}
            onEffectChange={(key, values, playNow) => {
              // Editing an effect plays it; a pick is written at once, a drag
              // through auto-save's usual pause.
              const play = (d: DeviceSettings): DeviceSettings => ({
                ...d,
                mode: key,
                deviceMode: key,
                [key]: { ...d[key], ...values },
              });
              if (playNow) {
                const next = editDevice(cfg, selected.ip, play);
                setCfg(next);
                // Picking again what's already picked changes nothing on disk;
                // with the lights switched off it still means "play this".
                void autoSave.flush(next).then(() => power.on === false && power.set(true));
              } else {
                editSelected(play);
              }
            }}
            onScenePick={async (scene) => {
              // Played at once: written now rather than after the usual pause.
              const next = editDevice(cfg, selected.ip, (d) => ({
                ...d,
                mode: "scene",
                deviceMode: "scene",
                scene,
              }));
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
