# groovee build tasks.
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
# pixmaps, not icons/hicolor/<N>x<N>: the artwork isn't a standard square size.
PIXDIR  := $(DESTDIR)$(PREFIX)/share/pixmaps

# Release builds strip debug info (-s -w) and drop local paths (-trimpath).
RELEASE_LDFLAGS := -s -w

.PHONY: help build gui gui-dev all release release-cli release-gui \
        install uninstall enable disable daemon test vet clean \
        android android-aar android-web android-install

help:
	@echo "Dev:"
	@echo "  build       build the groovee binary (CLI + daemon)"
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
	@echo "Android (needs gomobile, the Android SDK and NDK):"
	@echo "  android         build the APK (Go library, phone frontend, app)"
	@echo "  android-install build it, then install it on the phone with adb"
	@echo "Checks:"
	@echo "  test / vet / clean"

# --- dev builds ---
build:
	go build -o groovee ./cmd/groovee

gui:
	cd gui && wails build -tags $(WAILS_TAGS)

gui-dev:
	cd gui && wails dev -tags $(WAILS_TAGS)

all: build gui

daemon: build
	./groovee daemon

# --- Android app ---
# The Go side is bound with gomobile into libs/groovee.aar, the phone frontend
# is built into the app's assets, and Gradle packs both into a release APK
# (shrunk by R8, signed with the debug key: it's sideloaded, not published).
ANDROID_NDK_HOME ?= $(HOME)/Android/Sdk/ndk/29.0.13599879

android-aar:
	mkdir -p mobile/android/app/libs
	cd mobile && ANDROID_NDK_HOME=$(ANDROID_NDK_HOME) gomobile bind -target=android/arm64 -androidapi 26 \
		-trimpath -ldflags "$(RELEASE_LDFLAGS)" \
		-javapkg io.github.dovvai.groovee -o android/app/libs/groovee.aar ./bridge

android-web:
	cd gui/frontend && npm run build:mobile

android: android-aar android-web
	cd mobile/android && ./gradlew assembleRelease

android-install: android
	adb install -r mobile/android/app/build/outputs/apk/release/app-release.apk

# --- release builds ---
release: release-cli release-gui

release-cli:
	go build -trimpath -ldflags "$(RELEASE_LDFLAGS)" -o groovee ./cmd/groovee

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
	@test -x groovee && test -x gui/build/bin/groovee-gui || { \
		echo "error: binaries not built. Run 'make release' as your user first,"; \
		echo "       then 'sudo make install' (don't build under sudo — wails"; \
		echo "       is on your PATH, not root's)."; exit 1; }
	install -Dm755 groovee $(BINDIR)/groovee
	install -Dm755 gui/build/bin/groovee-gui $(BINDIR)/groovee-gui
	install -Dm644 packaging/groovee-gui.desktop $(APPDIR)/groovee-gui.desktop
	install -Dm644 assets/icon.png $(PIXDIR)/groovee.png
	sed 's|ExecStart=groovee daemon|ExecStart=$(PREFIX)/bin/groovee daemon|' \
		packaging/groovee.service | install -Dm644 /dev/stdin $(UNITDIR)/groovee.service
	@echo
	@echo "installed under $(PREFIX). start the tray daemon for your user:"
	@echo "  make enable       (or: systemctl --user enable --now groovee.service)"

uninstall:
	rm -f $(BINDIR)/groovee $(BINDIR)/groovee-gui
	rm -f $(APPDIR)/groovee-gui.desktop $(UNITDIR)/groovee.service
	rm -f $(PIXDIR)/groovee.png
	@echo "removed installed files (run 'make disable' first if it was enabled)"

# --- per-user daemon lifecycle (no sudo) ---
enable:
	systemctl --user daemon-reload
	systemctl --user enable --now groovee.service

disable:
	-systemctl --user disable --now groovee.service

# --- checks ---
test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -f groovee
	rm -rf gui/build/bin gui/frontend/dist
