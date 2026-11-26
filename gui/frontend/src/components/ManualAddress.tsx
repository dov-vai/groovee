import { useEffect, useState } from "react";
import { Button, Spinner } from "@heroui/react";
import { identify } from "../api";
import type { DeviceAddress, DeviceConfig } from "../config";
import { Hint, TextRow } from "./ui";

// Typing an address is a deliberate act with a deliberate end, so it commits on
// a button rather than per keystroke: reporting every character would make the
// window act on half-typed addresses — and the first digit alone would count as
// "a device is set", pulling the connect screen out from under you.
//
// Only the address is asked for. The device itself says what model it is when
// asked directly; the model field appears only when nothing answers, as the way
// to use the address anyway (a firewall can drop the reply while commands still
// get through).

export function ManualAddress({
  device,
  onApply,
}: {
  device: DeviceConfig;
  onApply: (device: DeviceAddress) => void;
}) {
  const [ip, setIp] = useState(device.ip);
  const [model, setModel] = useState(device.model);
  const [checking, setChecking] = useState(false);
  const [noAnswer, setNoAnswer] = useState(false);

  // Follow along when the device changes elsewhere (a pick from the list).
  useEffect(() => {
    setIp(device.ip);
    setModel(device.model);
    setNoAnswer(false);
  }, [device.ip, device.model]);

  const editIp = (v: string) => {
    setIp(v);
    setNoAnswer(false); // a new address deserves a fresh lookup
  };

  const typed = ip.trim();
  const dirty = typed !== device.ip || (noAnswer && model.trim() !== device.model);

  const apply = async () => {
    if (noAnswer) {
      onApply({ ip: typed, model: model.trim() });
      return;
    }
    setChecking(true);
    try {
      const d = await identify(typed);
      onApply({ ip: typed, model: d.Model || device.model });
    } catch {
      setNoAnswer(true);
    } finally {
      setChecking(false);
    }
  };

  return (
    <>
      <TextRow label="IP address" placeholder="192.168.1.200" value={ip} onChange={editIp} />
      {noAnswer && (
        <>
          <Hint>
            Nothing answered at that address. Check LAN Control is on in the Govee app, or enter
            the model to use it anyway.
          </Hint>
          <TextRow label="Model" placeholder="H6046" value={model} onChange={setModel} />
        </>
      )}
      <Button
        className="mt-2"
        isDisabled={!dirty || !typed}
        isPending={checking}
        size="sm"
        variant="outline"
        onPress={() => void apply()}
      >
        {checking && <Spinner color="current" size="sm" />}
        {checking ? "Checking" : "Use this address"}
      </Button>
    </>
  );
}
