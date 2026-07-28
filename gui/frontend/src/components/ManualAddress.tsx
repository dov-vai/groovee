import { useEffect, useState } from "react";
import { Button } from "@heroui/react";
import type { DeviceConfig } from "../config";
import { Hint, TextRow } from "./ui";

// Typing an address is a deliberate act with a deliberate end, so it commits on
// a button rather than per keystroke: reporting every character would make the
// window act on half-typed addresses — and the first digit alone would count as
// "a device is set", pulling the connect screen out from under you.

export function ManualAddress({
  device,
  onApply,
}: {
  device: DeviceConfig;
  onApply: (device: DeviceConfig) => void;
}) {
  const [ip, setIp] = useState(device.ip);
  const [model, setModel] = useState(device.model);

  // Follow along when the device changes elsewhere (a pick from the list).
  useEffect(() => {
    setIp(device.ip);
    setModel(device.model);
  }, [device.ip, device.model]);

  const dirty = ip.trim() !== device.ip || model.trim() !== device.model;
  const apply = () => onApply({ ip: ip.trim(), model: model.trim() });

  return (
    <>
      <TextRow label="IP address" placeholder="192.168.1.200" value={ip} onChange={setIp} />
      <TextRow label="Model" placeholder="H6046" value={model} onChange={setModel} />
      <Hint>The model decides how many segments the effects address.</Hint>
      <Button className="mt-2" isDisabled={!dirty} size="sm" variant="outline" onPress={apply}>
        Use this address
      </Button>
    </>
  );
}
