import { useCallback, useEffect, useRef, useState } from "react";
import { PowerIcon, SunIcon } from "@phosphor-icons/react";
import { Alert, Button, Card, Spinner } from "@heroui/react";
import { defaultDevice } from "../api";
import type { DeviceAddress, DeviceSettings, SceneConfig } from "../config";
import { useAutoSave } from "../hooks/useAutoSave";
import { useBrightness } from "../hooks/useBrightness";
import { useDiscovery } from "../hooks/useDiscovery";
import { usePower, usePowers } from "../hooks/usePower";
import { ConnectScreen } from "../components/ConnectScreen";
import { DevicePanel } from "../components/DevicePanel";
import { TopBar } from "../components/TopBar";
import { AutoHeight, SliderRow } from "../components/ui";
import { DeviceChips } from "./DeviceChips";
import * as phone from "./phone";

// The phone's one screen: the window's Device controls for one light at a
// time. The chips at the top pick the light; under them its power and
// brightness, then the Device tab's panels.
//
// There's no daemon here and no modes: whatever is tapped is sent to the light
// straight away (phone.play), and the list of devices with each one's last
// settings is saved on the phone so the panels open where they were left.
// Power and brightness aren't saved: they're read from the light, whenever
// the screen comes back, since the PC or the Govee app may have changed them.

/** Where the phone remembers which device it was editing. */
const SELECTED_KEY = "groovee.selected";

/** How often a drag (a slider, a colour wheel) sends what it's at. */
const PLAY_EVERY_MS = 250;

const rememberedIp = () => {
  try {
    return localStorage.getItem(SELECTED_KEY) ?? "";
  } catch {
    return "";
  }
};

/** list with the device at ip rewritten. */
const editDevice = (
  list: DeviceSettings[],
  ip: string,
  edit: (d: DeviceSettings) => DeviceSettings,
): DeviceSettings[] => list.map((d) => (d.ip === ip ? edit(d) : d));

// Models compare the way the Go side matches them.
const sameModel = (a: string, b: string) => a.trim().toUpperCase() === b.trim().toUpperCase();

/** What the screen knew when an edit was made, handed back once it's sent. */
interface PlayTag {
  /** The light read off. */
  wasOff: boolean;
  /** powerTaps at the time: a tap on the power button since outranks it. */
  powerTaps: number;
}

/** Sends a device's effect to it, one send at a time so they land in order. A
 *  pick goes at once; a drag goes out every PLAY_EVERY_MS, the value it ends
 *  on always last. onPlayed runs after each send the light took, with the tag
 *  of the edit sent. cancel drops a drag's send still waiting. */
function usePlay(
  onPlayed: (d: DeviceSettings, tag: PlayTag) => void,
  onError: (err: string) => void,
) {
  const line = useRef(Promise.resolve());
  const pending = useRef<{ d: DeviceSettings; tag: PlayTag } | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const latest = useRef({ onPlayed, onError });
  latest.current = { onPlayed, onError };

  const send = useCallback((d: DeviceSettings, tag: PlayTag) => {
    line.current = line.current.then(() =>
      phone.play(d).then(
        () => {
          latest.current.onError("");
          latest.current.onPlayed(d, tag);
        },
        (e) =>
          latest.current.onError(`Playing failed: ${e instanceof Error ? e.message : String(e)}`),
      ),
    );
    return line.current;
  }, []);

  const cancel = useCallback(() => {
    clearTimeout(timer.current);
    timer.current = undefined;
    pending.current = null;
  }, []);

  useEffect(() => cancel, [cancel]);

  const play = useCallback(
    (d: DeviceSettings, now: boolean, tag: PlayTag) => {
      if (now) {
        cancel(); // supersedes whatever a drag still had waiting
        return send(d, tag);
      }
      pending.current = { d, tag };
      timer.current ??= setTimeout(() => {
        timer.current = undefined;
        const next = pending.current;
        pending.current = null;
        if (next) void send(next.d, next.tag);
      }, PLAY_EVERY_MS);
      return line.current;
    },
    [send, cancel],
  );
  return { play, cancel };
}

export default function MobileApp() {
  const { devices: found, error: scanError, scanning, scan } = useDiscovery();
  const [list, setList] = useState<DeviceSettings[] | null>(null);
  const [error, setError] = useState("");
  const [playError, setPlayError] = useState("");
  const [chosenIp, setChosenIp] = useState(rememberedIp);
  const selected = list?.find((d) => d.ip === chosenIp) ?? list?.[0];
  const selectedIp = selected?.ip ?? "";
  // Read by work that outlives a render (a scan adding a device, a send
  // landing, quick edits in a row).
  const listRef = useRef(list);
  listRef.current = list;

  // Surface fatal errors at the top instead of leaving a silently dead screen.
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
  // the first one sticks too.
  useEffect(() => {
    if (!selectedIp) return;
    try {
      localStorage.setItem(SELECTED_KEY, selectedIp);
    } catch {
      // not remembered; the first device is selected next time
    }
  }, [selectedIp]);

  const brightness = useBrightness(selectedIp);
  const power = usePower(selectedIp);
  const lightsOn = power.on ?? true; // shown on until read
  const powerRef = useRef({ power, selectedIp });
  powerRef.current = { power, selectedIp };
  // Counts taps on the power button, so a send that lands after one doesn't
  // undo it.
  const powerTaps = useRef(0);
  // Both reads bind :4002, so one after the other, never at once.
  const syncLights = useCallback(
    async (ip: string) => {
      await brightness.syncFromDevice(ip);
      await power.syncFromDevice(ip);
    },
    [brightness.syncFromDevice, power.syncFromDevice],
  );

  // Picking something means "play this", so a light that read off when it was
  // picked is switched on once it has been sent, unless the power button was
  // tapped meanwhile: the last tap wins.
  const { play, cancel: cancelPlay } = usePlay((d, tag) => {
    const cur = powerRef.current;
    if (tag.wasOff && tag.powerTaps === powerTaps.current && d.ip === cur.selectedIp)
      cur.power.set(true);
  }, setPlayError);

  // A device new to the list starts from the defaults and is selected; one
  // already in it is just selected.
  const addDevice = useCallback(async (ip: string, model: string) => {
    const added = await defaultDevice(ip, model);
    setList((l) => (!l || l.some((d) => d.ip === ip) ? l : [...l, added]));
    setChosenIp(ip);
  }, []);

  const rescan = useCallback(async () => {
    const all = await scan();
    // One light on the network and none added yet: that's the one.
    if (all.length === 1 && !listRef.current?.length) await addDevice(all[0].IP, all[0].Model);
  }, [scan, addDevice]);

  // Until the list has loaded nothing is saved, so a file that failed to load
  // is never overwritten. An empty list goes looking for lights straight away;
  // otherwise scanning waits for the + chip, as it holds :4002 and would hold
  // up reading the lights.
  const scanWhenEmpty = useRef(rescan);
  scanWhenEmpty.current = rescan;
  useEffect(() => {
    phone
      .devices()
      .then((l) => {
        setList(l);
        if (!l.length) void scanWhenEmpty.current();
      })
      .catch((e) => setError(`Loading your devices failed: ${e}`));
  }, []);

  // Typing an address moves the device there with its settings; a device
  // already at that address is selected instead of duplicated.
  const changeAddress = useCallback((from: string, to: DeviceAddress) => {
    const wasSelected = (cur: string) =>
      (listRef.current?.find((d) => d.ip === cur) ?? listRef.current?.[0])?.ip === from;
    setChosenIp((cur) => (wasSelected(cur) ? to.ip : cur));
    if (to.ip !== from && listRef.current?.some((d) => d.ip === to.ip)) return;
    setList(
      (l) =>
        l &&
        editDevice(l, from, (d) => ({
          ...d,
          ip: to.ip,
          model: to.model,
          placement: sameModel(to.model, d.model) ? d.placement : [],
        })),
    );
  }, []);

  const renameDevice = useCallback(
    (ip: string, name: string) =>
      setList((l) => l && editDevice(l, ip, (d) => ({ ...d, name: name || undefined }))),
    [],
  );

  const removeDevice = useCallback((ip: string) => {
    const rest = listRef.current?.filter((d) => d.ip !== ip) ?? [];
    setList((l) => l && l.filter((d) => d.ip !== ip));
    setChosenIp((cur) => (cur === ip ? (rest[0]?.ip ?? "") : cur));
  }, []);

  // Show what the light is actually set to, not what this phone last sent:
  // on start, on picking another device, and on coming back to the app. A scan
  // holds :4002, which the reads need, so they wait it out.
  useEffect(() => {
    if (selectedIp && !scanning) void syncLights(selectedIp);
  }, [selectedIp, scanning, syncLights]);
  useEffect(() => {
    const refresh = () => {
      if (document.visibilityState === "visible" && selectedIp && !scanning)
        void syncLights(selectedIp);
    };
    document.addEventListener("visibilitychange", refresh);
    return () => document.removeEventListener("visibilitychange", refresh);
  }, [selectedIp, scanning, syncLights]);

  const save = useCallback(async (next: DeviceSettings[]) => {
    try {
      await phone.saveDevices(next);
      setError("");
      return true;
    } catch (e) {
      setError(`Saving failed: ${e}`);
      return false;
    }
  }, []);
  const autoSave = useAutoSave(list, save);

  /** Rewrites the selected device and plays the result. */
  const playEdit = (edit: (d: DeviceSettings) => DeviceSettings, now: boolean) => {
    const cur = listRef.current;
    const d = cur?.find((x) => x.ip === selectedIp);
    if (!cur || !d) return;
    const next = edit(d);
    const nextList = editDevice(cur, selectedIp, () => next);
    // Seen by the next edit even before this one renders.
    listRef.current = nextList;
    setList(nextList);
    // A pick is saved at once; a drag through auto-save's usual pause.
    if (now) void autoSave.flush(nextList);
    return play(next, now, { wasOff: power.on === false, powerTaps: powerTaps.current });
  };

  const onScenePick = async (scene: SceneConfig) => {
    await playEdit((d) => ({ ...d, mode: "scene", deviceMode: "scene", scene }), true);
  };

  const powers = usePowers(list?.map((d) => d.ip) ?? [], !scanning);
  // The selected light's own reading is the fresher one: it's re-read on
  // coming back, and follows the power button.
  const chipPowers = selectedIp ? { ...powers, [selectedIp]: power.on ?? powers[selectedIp] } : powers;
  const discovery = { devices: found, error: scanError, scanning };
  const onRescan = () => void rescan();
  const alert = [error, playError].filter(Boolean).join("\n");

  return (
    <div className="mx-auto max-w-2xl overflow-x-clip px-4 pt-4 pb-8">
      {alert && (
        <Alert className="mb-4" status="danger">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Title>Something went wrong</Alert.Title>
            <Alert.Description className="break-words whitespace-pre-wrap">{alert}</Alert.Description>
          </Alert.Content>
        </Alert>
      )}

      <TopBar />

      {!list ? (
        !error && (
          <div className="flex items-center gap-3 py-10 text-sm text-muted">
            <Spinner size="sm" /> Loading your devices…
          </div>
        )
      ) : !selected ? (
        <ConnectScreen
          controller="this phone"
          discovery={discovery}
          host="this phone"
          onAdd={addDevice}
          onRescan={onRescan}
        />
      ) : (
        <>
          <DeviceChips
            devices={list}
            discovery={discovery}
            powers={chipPowers}
            selectedIp={selected.ip}
            onAdd={addDevice}
            onChangeAddress={changeAddress}
            onRemove={removeDevice}
            onRename={renameDevice}
            onRescan={onRescan}
            onSelect={setChosenIp}
          />

          <Card className="mb-3.5 flex-row items-center gap-3 px-4 py-2.5">
            {/* The whole device. Unknown until read: shown on. */}
            <Button
              isIconOnly
              aria-label={lightsOn ? "Turn the lights off" : "Turn the lights on"}
              aria-pressed={lightsOn}
              className="rounded-full"
              size="sm"
              variant={lightsOn ? "primary" : "outline"}
              onPress={() => {
                // A drag's send still waiting would land after this and
                // count as picking something.
                powerTaps.current++;
                cancelPlay();
                power.set(!lightsOn);
              }}
            >
              <PowerIcon weight="bold" />
            </Button>
            <div className="min-w-0 flex-1">
              {/* The value beside the label and the track under both, as
                  Brightness has the card to itself: a phone is too narrow to
                  fit all three on one line and still leave a track to drag.
                  The value keeps the desktop's width: sized to its input
                  instead, it spreads over the label. */}
              <SliderRow
                className="grid-cols-[1fr_4.5rem]! gap-y-1 [grid-template-areas:'label_output'_'track_track']!"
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

          <Card className="mb-3.5 p-4">
            {/* Eases every height change in here: sub-tabs, categories. */}
            <AutoHeight>
              <DevicePanel
                cfg={selected}
                onEffectChange={(key, values, playNow) =>
                  void playEdit(
                    (d) => ({ ...d, mode: key, deviceMode: key, [key]: { ...d[key], ...values } }),
                    !!playNow,
                  )
                }
                onScenePick={onScenePick}
              />
            </AutoHeight>
          </Card>
        </>
      )}
    </div>
  );
}
