import "./style.css";
import { GetConfig, SaveConfig, Quit } from "./api";
import { state } from "./state";
import { $ } from "./dom";
import { hydrateIcons, icon } from "./icons";
import { initZoom } from "./zoom";
import { initDevices } from "./devices";
import { initBrightness, sendBrightness } from "./brightness";
import { render, collect, initForm } from "./form";

function setStatus(msg: string, iconName = ""): void {
  const s = $("status");
  s.innerHTML = iconName ? icon(iconName) : "";
  s.appendChild(document.createTextNode(msg));
}

// showError surfaces a fatal error at the top of the window instead of leaving a
// silently dead UI (which is what a boot exception looks like otherwise).
function showError(msg: string): void {
  let bar = document.getElementById("errbar");
  if (!bar) {
    bar = document.createElement("div");
    bar.id = "errbar";
    document.querySelector(".wrap")?.prepend(bar);
  }
  bar.textContent = msg;
}
window.addEventListener("error", (e) => showError(`Error: ${e.message}`));
window.addEventListener("unhandledrejection", (e) => showError(`Error: ${e.reason}`));

async function save(): Promise<boolean> {
  collect();
  if (state.cfg.mode !== "off" && !state.cfg.device.ip) {
    setStatus("Pick a device first (or set an IP).");
    return false;
  }
  try {
    await SaveConfig(state.cfg);
    await sendBrightness(); // one-off device command, applied with the config
    setStatus("Saved", "check");
    return true;
  } catch (e) {
    setStatus(`Error: ${e}`);
    return false;
  }
}

// runStep isolates a boot phase so one failure doesn't cascade and kill the rest
// of the UI (mode toggle, scan, etc.). The failing phase is reported.
function runStep(name: string, fn: () => void): void {
  try {
    fn();
  } catch (e) {
    console.error(`${name} failed:`, e);
    showError(`${name} failed: ${e}`);
  }
}

async function boot(): Promise<void> {
  runStep("icons", () => hydrateIcons());
  runStep("zoom", initZoom);

  try {
    state.cfg = await GetConfig();
  } catch (e) {
    showError(`Loading config failed: ${e}`);
    return;
  }

  runStep("render", render);
  runStep("controls", initForm);
  runStep("devices", initDevices);
  runStep("brightness", initBrightness);

  $("btn-save").onclick = () => void save();
  $("btn-savedone").onclick = async () => {
    if (await save()) Quit();
  };
}

void boot();
