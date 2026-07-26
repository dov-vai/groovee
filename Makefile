# govee-sync build tasks.
#
# The GUI is a separate Wails module and Fedora ships webkit2gtk-4.1 (Wails
# defaults to 4.0), so every wails command needs `-tags webkit2_41`. That tag
# lives here (WAILS_TAGS) so you never have to remember it.

WAILS_TAGS ?= webkit2_41

# Standard install prefix. `sudo make install` puts everything under /usr/local;
# override for a user-local install without sudo:  make install PREFIX=$HOME/.local
# DESTDIR is honored for staged/packaging builds.
PREFIX  ?= /usr/local
DESTDIR ?=
BINDIR  := $(DESTDIR)$(PREFIX)/bin
APPDIR  := $(DESTDIR)$(PREFIX)/share/applications
UNITDIR := $(DESTDIR)$(PREFIX)/lib/systemd/user

# Release builds strip debug info (-s -w) and drop local paths (-trimpath).
RELEASE_LDFLAGS := -s -w

.PHONY: help build gui gui-dev all release release-cli release-gui \
        install uninstall enable disable daemon test vet clean

help:
	@echo "Dev:"
	@echo "  build       build the govee-sync binary (CLI + daemon)"
	@echo "  gui         build the native config window (wails)"
	@echo "  gui-dev     run the GUI with live reload"
	@echo "  daemon      build then run the tray daemon"
	@echo "Release / install (PREFIX=$(PREFIX)):"
	@echo "  release     stripped builds of both binaries (run as your user)"
	@echo "  install     copy pre-built binaries, desktop entry, systemd unit"
	@echo "              (build first:  make release && sudo make install)"
	@echo "  enable      enable+start the daemon for the current user (no sudo)"
	@echo "  disable     stop+disable it for the current user"
	@echo "  uninstall   remove installed files"
	@echo "Checks:"
	@echo "  test / vet / clean"

# --- dev builds ---
build:
	go build -o govee-sync ./cmd/govee-sync

gui:
	cd gui && wails build -tags $(WAILS_TAGS)

gui-dev:
	cd gui && wails dev -tags $(WAILS_TAGS)

all: build gui

daemon: build
	./govee-sync daemon

# --- release builds ---
release: release-cli release-gui

release-cli:
	go build -trimpath -ldflags "$(RELEASE_LDFLAGS)" -o govee-sync ./cmd/govee-sync

release-gui:
	cd gui && wails build -clean -trimpath -tags $(WAILS_TAGS) -ldflags "$(RELEASE_LDFLAGS)"

# --- system install (sudo for /usr/local) ---
# install only COPIES pre-built artifacts, it does not build: `wails` lives on
# your user's PATH (~/go/bin), not root's, so building under sudo would fail.
# Build as yourself first, then install:  make release && sudo make install
#
# The systemd unit is a *user* service (tray/portal/audio live in the login
# session), so it's installed to the prefix's user-unit dir with an absolute
# ExecStart, but left for each user to `enable`.
install:
	@test -x govee-sync && test -x gui/build/bin/govee-sync-gui || { \
		echo "error: binaries not built. Run 'make release' as your user first,"; \
		echo "       then 'sudo make install' (don't build under sudo — wails"; \
		echo "       is on your PATH, not root's)."; exit 1; }
	install -Dm755 govee-sync $(BINDIR)/govee-sync
	install -Dm755 gui/build/bin/govee-sync-gui $(BINDIR)/govee-sync-gui
	install -Dm644 packaging/govee-sync-gui.desktop $(APPDIR)/govee-sync-gui.desktop
	sed 's|ExecStart=govee-sync daemon|ExecStart=$(PREFIX)/bin/govee-sync daemon|' \
		packaging/govee-sync.service | install -Dm644 /dev/stdin $(UNITDIR)/govee-sync.service
	@echo
	@echo "installed under $(PREFIX). start the tray daemon for your user:"
	@echo "  make enable       (or: systemctl --user enable --now govee-sync.service)"

uninstall:
	rm -f $(BINDIR)/govee-sync $(BINDIR)/govee-sync-gui
	rm -f $(APPDIR)/govee-sync-gui.desktop $(UNITDIR)/govee-sync.service
	@echo "removed installed files (run 'make disable' first if it was enabled)"

# --- per-user daemon lifecycle (no sudo) ---
enable:
	systemctl --user daemon-reload
	systemctl --user enable --now govee-sync.service

disable:
	-systemctl --user disable --now govee-sync.service

# --- checks ---
test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -f govee-sync
	rm -rf gui/build/bin gui/frontend/dist
