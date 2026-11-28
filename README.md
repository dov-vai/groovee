
<p align="center">
    <img src="assets/icon.png" alt="Weave logo" width="20%">
</p>
<h1 align="center">groovee</h1>

<p align="center">Ambient lighting for Govee devices</p>

Syncs your Govee lights to your screen or your music, over the LAN.

Built for the **H6046 light bars** and **H6022 desk lamp** on a **KDE/Wayland** Linux desktop.

<p align="center">
    <img width="50%" alt="Video Sync GUI" src="https://github.com/user-attachments/assets/4a3a6098-93cf-447c-8c1a-5ec09831ae02" />
</p>

# Features

- Video sync - mirrors your monitor's edges onto the bars
- Audio sync - four reactive effects: bass bounce, gravity, scroll, band split
- Color themes, including one built live from the playing track's album art
- Built in device scenes, music mode, DIY (from the official app)
- Tray icon to switch modes, scroll it to change brightness
- Lights off on screen lock and suspend, restored when you're back
- Lights off when you shut down or log out
- Device placement editor for video sync
- Multi device support

# Requirements

## Device

- **"LAN Control" enabled** in the Govee Home app, or it won't answer discovery
- On the same network as your machine

## System

- A Wayland compositor with the XDG desktop portal, for video sync
- `gstreamer` with the PipeWire plugin, for video sync
- `parec` and `pactl` (`pulseaudio-utils` / `pipewire-pulse`), for audio sync

# Building

Go 1.25+, plus the GUI's cgo dependencies (Fedora names):

```bash
sudo dnf install gcc pkgconf gtk3-devel webkit2gtk4.1-devel
go install github.com/wailsapp/wails/v2/cmd/wails@latest
```

Then:

```bash
make release          # build both binaries
sudo make install
make enable           # start the tray daemon
```

The daemon runs as a systemd user service.

# Devices

Explicitly supported:

- H6046
- H6022

Govee's LAN API doesn't report segment geometry, so models are described in a
small catalog. Anything else falls back to a single generic bar, the layout is just a guess. `groovee seglayout <ip>` paints each segment a distinct color so you can count the real ones.

# Contributing

Contributions are always appreciated. Run `gofmt` before opening a pull request.

Feel free to open an issue if you have a suggestion or a device support request.

# Credits

- [LumiSync](https://github.com/Minlor/LumiSync) - used as protocol reference. 🫶

# LICENSE

GNU Affero General Public License 3.0 or later.

See [LICENSE](LICENSE) for the full text.
