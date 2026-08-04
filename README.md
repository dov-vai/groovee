
<p align="center">
    <img src="assets/icon.png" alt="Weave logo" width="20%">
</p>
<h1 align="center">groovee</h1>

<p align="center">Ambient lighting for Govee devices</p>

Syncs your Govee lights to your screen or your music, over the LAN.

Built for the **H6046 light bars** on a **KDE/Wayland** Linux desktop.

<p align="center">
    <img width="32%" alt="Video Sync GUI" src="https://github.com/user-attachments/assets/450a5094-f1c3-42a0-bbc9-96cc86784f6a" />
    <img width="32%" alt="Audio Sync GUI" src="https://github.com/user-attachments/assets/f97349d4-9db1-4a07-b4c1-53c759a72721" />
</p>

# Features

- Video sync - mirrors your monitor's edges onto the bars
- Audio sync - four reactive effects: bass bounce, gravity, scroll, band split
- Color themes, including one built live from the playing track's album art
- Tray icon to switch modes, scroll it to change brightness
- Config window, launched from the tray
- Lights off on screen lock and suspend, restored when you're back
- Lights off when you shut down or log out
- Per-bar geometry, so the two bars aren't treated as one smeared strip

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
