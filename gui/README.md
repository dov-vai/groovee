# govee-sync-gui (native config window)

The on-demand configuration window, built with [Wails v2](https://wails.io). It's
a **separate Go module** (its own `go.mod`) so the main module's `go build ./...`
stays free of the webkit/cgo dependency. It edits `~/.config/govee-sync/config.json`;
the daemon watches that file and applies changes live. The config file is the
only contract, so this GUI is fully swappable.

The daemon's tray launches this binary if it's on `PATH` (or sitting next to the
daemon binary); otherwise it falls back to the built-in web GUI (`govee-sync gui`),
so you always have a working config window even before building this.

## Prerequisites (Fedora)

The webkit **runtime** is usually already present; you need the **-devel** headers
plus GTK3 and a C compiler (cgo):

```bash
sudo dnf install gcc pkgconf gtk3-devel webkit2gtk4.1-devel
```

> Fedora ships **webkit2gtk-4.1**, but Wails defaults to 4.0 — so every build/dev
> command below passes `-tags webkit2_41`. (On distros with 4.0 headers, drop the tag.)

Install the Wails CLI (the module pins the same version in `go.mod`) and make
sure `~/go/bin` is on your `PATH`:

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@latest   # currently v2.13.0
wails doctor            # verifies toolchain + system deps
```

## Build

```bash
cd gui
wails build -tags webkit2_41
# → produces gui/build/bin/govee-sync-gui
```

Install it where the tray can find it (anywhere on `PATH`, or beside the
`govee-sync` binary):

```bash
install build/bin/govee-sync-gui ~/.local/bin/
```

Now the tray's **Configure…** opens the native window. You can also run it directly:

```bash
govee-sync-gui
```

## Develop (live reload)

```bash
cd gui
wails dev -tags webkit2_41
```

## How it's wired

- `main.go` — `wails.Run`, embeds `frontend/dist`, binds `App`.
- `app.go` — the bound API: `GetConfig`, `SaveConfig`, `Discover`, `Quit`. These
  reuse the main module's `internal/config` and `internal/govee` (via the
  `replace` directive), so there is no schema drift with the daemon.
- `frontend/` — a **Vite + TypeScript** app (no framework). `index.html` is
  markup only; logic lives in `src/*.ts` split by concern:
  - `api.ts` — typed façade over the generated bindings.
  - `devices.ts` — discovery-first device picker (scans on open, lists devices,
    manual entry behind "Advanced").
  - `form.ts` — typed config ↔ DOM binding + the dynamic row editors.
  - `zoom.ts` — persistent UI zoom (buttons + Ctrl +/−/0).
  - `main.ts` — boot + save wiring.
- `frontend/wailsjs/` — **generated** by Wails from the Go structs, so
  `GetConfig`/`SaveConfig`/`Discover` and the `config.Config`/`govee.Device`
  types stay in sync with the backend automatically (no hand-written types).
  `wails build`/`wails dev` regenerate it.

The frontend build is real (`npm install` + `tsc --noEmit && vite build`), driven
by `wails.json`'s `frontend:install`/`frontend:build`. `node_modules/` and
`frontend/dist/` are gitignored (dist is regenerated on every build).
