import { Discover, type Device } from "./api";
import { state } from "./state";
import { $, el } from "./dom";
import { icon } from "./icons";
import { refreshBrightness, syncBrightnessFromDevice } from "./brightness";

// Discovery-first device picker: scans on open, lists found devices to pick
// from (each carries IP *and* model, so a pick fills both), with manual entry
// tucked behind the "Advanced" disclosure.

let found: Device[] = [];
let scanError = "";

export function initDevices(): void {
  $("btn-rescan").onclick = rescan;
  const ip = $<HTMLInputElement>("dev-ip");
  ip.addEventListener("input", () => {
    state.cfg.device.ip = ip.value.trim();
    render();
    refreshBrightness();
  });
  rescan();
}

async function rescan(): Promise<void> {
  const box = $("devices");
  box.innerHTML = `<span class="empty"><span class="spin">${icon("spinner")}</span> Scanning…</span>`;
  scanError = "";
  try {
    found = (await Discover()) ?? [];
  } catch (e) {
    found = [];
    scanError = String(e);
  }
  // Auto-select when there's exactly one device and none is chosen yet, so the
  // highlight always reflects real state (no "looks selected but isn't").
  if (found.length === 1 && !state.cfg.device.ip) {
    select(found[0]); // select() reads the level itself
  } else {
    render();
    void syncBrightnessFromDevice();
  }
}

function render(): void {
  const box = $("devices");
  box.replaceChildren();

  if (found.length === 0) {
    const msg = el(`<span class="empty"></span>`);
    msg.textContent = scanError
      ? `Scan failed: ${scanError}`
      : "No devices found. Make sure LAN Control is enabled and you're on the same network, then Rescan, or enter an IP manually below.";
    box.appendChild(msg);
    if (!state.cfg.device.ip) $<HTMLDetailsElement>("advanced").open = true;
    return;
  }

  for (const d of found) {
    const row = el(
      `<div class="dev">${icon("lightbulb")}<div><div class="model"></div><div class="meta"></div></div></div>`,
    );
    if (state.cfg.device.ip === d.IP) row.classList.add("sel");
    row.querySelector<HTMLDivElement>(".model")!.textContent = d.Model || "Govee device";
    row.querySelector<HTMLDivElement>(".meta")!.textContent = `${d.IP} · ${d.MAC}`;
    row.onclick = () => select(d);
    box.appendChild(row);
  }
}

function select(d: Device): void {
  state.cfg.device.ip = d.IP;
  state.cfg.device.model = d.Model || state.cfg.device.model;
  $<HTMLInputElement>("dev-ip").value = d.IP;
  $<HTMLInputElement>("dev-model").value = state.cfg.device.model || "";
  render();
  refreshBrightness();
  void syncBrightnessFromDevice();
}
