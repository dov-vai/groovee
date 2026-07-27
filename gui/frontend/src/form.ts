import { state } from "./state";
import { $, el, inputVal, inputInt } from "./dom";
import { AudioSources, Defaults, ClearRestoreToken, type AudioSource } from "./api";
import { icon } from "./icons";
import { config } from "../wailsjs/go/models";

// Bridges the config object and the mode-based form. render() writes cfg →
// controls, collect() reads controls → cfg, initForm() wires the mode toggle,
// sliders, dropdowns, theme swatches, edge chips, and dynamic rows. Typed
// against the Wails-generated Config.

const fmt = (v: number) => String(Math.round(v * 100) / 100);

// Theme presets, with a CSS gradient for the swatch preview.
const THEMES: { key: string; name: string; css: string; icon?: string }[] = [
  { key: "vu", name: "VU", css: "linear-gradient(160deg,#22c55e,#eab308,#ef4444)" },
  { key: "fire", name: "Fire", css: "linear-gradient(160deg,#ef4444,#f97316,#fde047)" },
  { key: "ocean", name: "Ocean", css: "linear-gradient(160deg,#22d3ee,#3b82f6,#1e3a8a)" },
  { key: "rainbow", name: "Rainbow", css: "linear-gradient(160deg,#ff0000,#ffff00,#00ff00,#00ffff,#0000ff,#ff00ff)" },
  { key: "nebula", name: "Nebula", css: "linear-gradient(160deg,#10b981,#22d3ee,#8b5cf6,#f472b6)" },
  { key: "dusk", name: "Dusk", css: "linear-gradient(160deg,#7e2268,#ec4899,#f97316,#fde047)" },
  { key: "vapor", name: "Vapor", css: "linear-gradient(160deg,#ec4899,#22d3ee,#a855f7,#f97316)" },
  { key: "gem", name: "Gem", css: "linear-gradient(160deg,#059669,#2563eb,#9333ea,#e11d48)" },
  { key: "white", name: "White", css: "linear-gradient(160deg,#ffffff,#ffffff)" },
  { key: "album", name: "Album", css: "", icon: "disc" },
];

let themeKey = "vu"; // "vu" | "fire" | "ocean" | "rainbow" | "custom"

export function render(): void {
  const cfg = state.cfg;
  // Keep the manual-entry inputs in sync with the config; collect() reads them
  // back, so if they're stale/empty they'd clobber the real device on save.
  $<HTMLInputElement>("dev-ip").value = cfg.device.ip || "";
  $<HTMLInputElement>("dev-model").value = cfg.device.model || "";
  setMode(cfg.mode || "off");

  const v = cfg.video;
  setRange("v-fps", v.fps);
  setRange("v-edgeFrac", v.edgeFrac);
  setRange("v-smoothing", v.smoothing);
  setRange("v-fadeOut", v.fadeOut);
  setRange("v-saturation", v.saturation);
  $<HTMLInputElement>("v-gamma").checked = !!v.gammaCorrect;
  renderMapping(v.mapping ?? []);

  const a = cfg.audio;
  $<HTMLSelectElement>("a-effect").value = a.effect || "bassBounce";
  updateEffectUI(a.effect || "bassBounce");
  setRange("a-fps", a.fps);
  setRange("a-attack", a.bassBounce.attack);
  setRange("a-release", a.bassBounce.release);
  setRange("a-cutoff", a.bassBounce.bassCutoffHz);
  setRange("a-gain", a.bassBounce.gain);
  setRange("a-contrast", a.bassBounce.contrast);
  const th = a.bassBounce.theme ?? {};
  themeKey = th.gradient && th.gradient.length ? "custom" : th.preset || "vu";
  renderThemes();
  renderStops(th.gradient && th.gradient.length ? th.gradient : ["#00ff00", "#ff0000"]);

  $<HTMLSelectElement>("s-onlock").value = cfg.session?.onLock || "off";

  const lay = cfg.layout;
  $<HTMLInputElement>("lay-on").checked = !!lay;
  if (lay) {
    $<HTMLInputElement>("lay-segments").value = String(lay.segments);
    renderBars(lay.bars ?? []);
  } else {
    $<HTMLInputElement>("lay-segments").value = "20";
    renderBars([{ start: 0, count: 10 }, { start: 10, count: 10 }]);
  }
  toggleLayout();
}

export function collect(): void {
  const cfg = state.cfg;
  cfg.device.ip = inputVal("dev-ip");
  cfg.device.model = inputVal("dev-model");

  const v = cfg.video;
  v.fps = rangeInt("v-fps");
  v.edgeFrac = rangeNum("v-edgeFrac");
  v.smoothing = rangeNum("v-smoothing");
  v.fadeOut = rangeNum("v-fadeOut");
  v.saturation = rangeNum("v-saturation");
  v.gammaCorrect = $<HTMLInputElement>("v-gamma").checked;
  v.mapping = rows("v-mapping").map((d) => ({
    edge: d.querySelector(".chip.on[data-edge]")?.getAttribute("data-edge") || "left",
    flip: d.querySelector<HTMLElement>(".chip.flip")!.classList.contains("on"),
  }));

  const a = cfg.audio;
  a.effect = $<HTMLSelectElement>("a-effect").value;
  a.fps = rangeInt("a-fps");
  a.source = $<HTMLSelectElement>("a-source").value;
  a.bassBounce.attack = rangeNum("a-attack");
  a.bassBounce.release = rangeNum("a-release");
  a.bassBounce.bassCutoffHz = rangeNum("a-cutoff");
  a.bassBounce.gain = rangeNum("a-gain");
  a.bassBounce.contrast = rangeNum("a-contrast");
  a.bassBounce.theme = themeKey === "custom"
    ? config.Theme.createFrom({ gradient: rows("a-stops").map((d) => d.querySelector<HTMLInputElement>(".s-col")!.value) })
    : config.Theme.createFrom({ preset: themeKey });

  cfg.session = config.Session.createFrom({ onLock: $<HTMLSelectElement>("s-onlock").value });

  cfg.layout = $<HTMLInputElement>("lay-on").checked
    ? config.LayoutConfig.createFrom({
        segments: inputInt("lay-segments") || 1,
        bars: rows("bars").map((d) => ({
          start: parseInt(d.querySelector<HTMLInputElement>(".b-start")!.value, 10) || 0,
          count: parseInt(d.querySelector<HTMLInputElement>(".b-count")!.value, 10) || 1,
        })),
      })
    : undefined;
}

export function initForm(): void {
  document.querySelectorAll<HTMLButtonElement>(".seg-btn").forEach((btn) => {
    btn.onclick = () => setMode(btn.dataset.mode!);
  });
  document.querySelectorAll<HTMLInputElement>("input[type=range]:not(#br)").forEach((r) => {
    r.addEventListener("input", () => syncOutput(r));
  });
  const eff = $<HTMLSelectElement>("a-effect");
  eff.onchange = () => updateEffectUI(eff.value);
  $("btn-reset-audio").onclick = () => void resetAudioTuning();
  $<HTMLInputElement>("lay-on").onchange = toggleLayout;
  $("btn-addmap").onclick = () => {
    const box = $("v-mapping");
    box.appendChild(mapRow({ edge: box.children.length ? "right" : "left", flip: false }, box.children.length));
  };
  $("btn-addstop").onclick = () => { $("a-stops").appendChild(stopRow("#ffffff")); updatePreview(); };
  $("btn-addbar").onclick = () => $("bars").appendChild(barRow({ start: 0, count: 10 }));
  $("btn-repick").onclick = () => void repickMonitor();

  void loadSources();
}

// repickMonitor forgets the remembered monitor. The daemon notices the cleared
// token and reopens the portal, so the picker returns — right away if video sync
// is running, otherwise the next time it starts. The button confirms in place,
// since with video off there's nothing else to see.
async function repickMonitor(): Promise<void> {
  const btn = $<HTMLButtonElement>("btn-repick");
  const label = btn.innerHTML;
  try {
    await ClearRestoreToken();
    btn.textContent = "Cleared";
  } catch (e) {
    btn.textContent = `Failed: ${e}`;
  }
  setTimeout(() => (btn.innerHTML = label), 1500);
}

// ---- audio sources dropdown ----
async function loadSources(): Promise<void> {
  const sel = $<HTMLSelectElement>("a-source");
  const current = state.cfg.audio.source || "";
  let list: AudioSource[] = [];
  try {
    list = (await AudioSources()) ?? [];
  } catch {
    list = [];
  }
  sel.replaceChildren();
  addOption(sel, "", "Default output");
  for (const s of list) addOption(sel, s.Name, s.Description || s.Name);
  if (current && ![...sel.options].some((o) => o.value === current)) addOption(sel, current, current);
  sel.value = current;
}
function addOption(sel: HTMLSelectElement, value: string, label: string): void {
  const o = document.createElement("option");
  o.value = value;
  o.textContent = label;
  sel.appendChild(o);
}

// ---- effect ----
// These effects read the bass envelope (so the bass-tuning sliders apply).
// Band split runs purely off the normalized spectral bands, so its tuning
// sliders would do nothing and stay hidden.
const BASS_EFFECTS = new Set(["bassBounce", "gravity", "scroll"]);
function updateEffectUI(effect: string): void {
  $("bass-params").hidden = !BASS_EFFECTS.has(effect);
}

// resetAudioTuning restores the bass-tuning sliders to the backend defaults (the
// same values the daemon ships with), without touching the device or theme.
async function resetAudioTuning(): Promise<void> {
  const bb = (await Defaults()).audio.bassBounce;
  setRange("a-attack", bb.attack);
  setRange("a-release", bb.release);
  setRange("a-cutoff", bb.bassCutoffHz);
  setRange("a-gain", bb.gain);
  setRange("a-contrast", bb.contrast);
}

// ---- mode ----
function setMode(mode: string): void {
  state.cfg.mode = mode;
  document.querySelectorAll<HTMLElement>(".seg-btn").forEach((b) => b.classList.toggle("active", b.dataset.mode === mode));
  for (const m of ["off", "video", "audio"]) {
    $(`panel-${m}`).classList.toggle("show", m === mode);
  }
}

// ---- sliders ----
function setRange(id: string, value: number): void {
  const e = $<HTMLInputElement>(id);
  e.value = String(value);
  syncOutput(e);
}
function syncOutput(e: HTMLInputElement): void {
  const out = document.getElementById(`${e.id}-out`);
  if (out) out.textContent = fmt(parseFloat(e.value));
}
const rangeNum = (id: string) => parseFloat($<HTMLInputElement>(id).value);
const rangeInt = (id: string) => parseInt($<HTMLInputElement>(id).value, 10);
const rows = (id: string) => [...$(id).children] as HTMLElement[];

// ---- theme swatches ----
function renderThemes(): void {
  const box = $("a-theme");
  box.replaceChildren();
  for (const t of THEMES) box.appendChild(swatch(t.key, t.name, t.css, t.icon));
  box.appendChild(swatch("custom", "Custom", "", "droplet"));
  const custom = themeKey === "custom";
  $("a-custom").hidden = !custom;
  if (custom && $("a-stops").children.length === 0) renderStops(["#00ff00", "#ff0000"]);
}
function swatch(key: string, name: string, css: string, iconName?: string): HTMLElement {
  const div = el(`<div class="swatch"><div class="dot"></div><div class="name"></div></div>`);
  const dot = div.querySelector<HTMLDivElement>(".dot")!;
  if (iconName) { dot.classList.add("custom"); dot.innerHTML = icon(iconName); }
  else if (css) dot.style.backgroundImage = css;
  div.querySelector<HTMLDivElement>(".name")!.textContent = name;
  if (key === themeKey) div.classList.add("sel");
  div.onclick = () => { themeKey = key; renderThemes(); };
  return div;
}

// ---- gradient stops ----
function renderStops(stops: string[]): void {
  const box = $("a-stops");
  box.replaceChildren();
  stops.forEach((s) => box.appendChild(stopRow(s)));
  updatePreview();
}
function stopRow(hex: string): HTMLElement {
  const div = el(`<div class="stoprow"><input type="color" class="s-col"><button class="link remove">${icon("x")}</button></div>`);
  const col = div.querySelector<HTMLInputElement>(".s-col")!;
  col.value = /^#/.test(hex) ? hex : `#${hex}`;
  col.addEventListener("input", updatePreview);
  div.querySelector<HTMLButtonElement>("button")!.onclick = () => { div.remove(); updatePreview(); };
  return div;
}
function updatePreview(): void {
  const cols = rows("a-stops").map((d) => d.querySelector<HTMLInputElement>(".s-col")!.value);
  const stops = cols.length === 1 ? [cols[0], cols[0]] : cols;
  $("a-preview").style.background = stops.length ? `linear-gradient(90deg, ${stops.join(",")})` : "";
}

// ---- bar mapping (video) ----
function renderMapping(items: config.BarMapping[]): void {
  const box = $("v-mapping");
  box.replaceChildren();
  items.forEach((m, i) => box.appendChild(mapRow(m, i)));
}
function mapRow(m: config.BarMapping, i: number): HTMLElement {
  const div = el(`<div class="maprow">
    <span class="barlabel">bar ${i}</span>
    <div class="chips edge">
      <button class="chip" data-edge="left">Left</button>
      <button class="chip" data-edge="right">Right</button>
    </div>
    <button class="chip flip">Flip</button>
    <button class="link remove">${icon("x")}</button></div>`);
  const edges = div.querySelectorAll<HTMLButtonElement>(".chip[data-edge]");
  edges.forEach((c) => {
    c.classList.toggle("on", c.dataset.edge === (m.edge || "left"));
    c.onclick = () => edges.forEach((e) => e.classList.toggle("on", e === c));
  });
  const flip = div.querySelector<HTMLButtonElement>(".chip.flip")!;
  flip.classList.toggle("on", !!m.flip);
  flip.onclick = () => flip.classList.toggle("on");
  div.querySelector<HTMLButtonElement>(".remove")!.onclick = () => { div.remove(); reindexMapping(); };
  return div;
}
function reindexMapping(): void {
  rows("v-mapping").forEach((d, i) => (d.querySelector<HTMLSpanElement>(".barlabel")!.textContent = `bar ${i}`));
}

// ---- layout override ----
function toggleLayout(): void {
  $("layout-body").hidden = !$<HTMLInputElement>("lay-on").checked;
}
function renderBars(bars: config.BarConfig[]): void {
  const box = $("bars");
  box.replaceChildren();
  bars.forEach((b) => box.appendChild(barRow(b)));
}
function barRow(b: config.BarConfig): HTMLElement {
  const div = el(`<div class="barrow field">
    <span class="muted">start</span><input type="number" class="b-start" min="0" style="min-width:64px">
    <span class="muted">count</span><input type="number" class="b-count" min="1" style="min-width:64px">
    <button class="link remove">${icon("x")}</button></div>`);
  div.querySelector<HTMLInputElement>(".b-start")!.value = String(b.start || 0);
  div.querySelector<HTMLInputElement>(".b-count")!.value = String(b.count || 1);
  div.querySelector<HTMLButtonElement>(".remove")!.onclick = () => div.remove();
  return div;
}
