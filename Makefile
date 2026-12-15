# Hush. `make` lists what you can do.
#
#   make run                        play Hush without installing it
#   make install                    put Hush.app in /Applications (macOS)
#   make install APPDIR=~/Applications
#
# APPDIR:  where `install` puts the app, and where `uninstall` looks for it.
# TRASH:   where `uninstall` moves the app. Nothing is deleted outright.
# VERSION: shown in Finder and by `hush --version`.
APPDIR  ?= /Applications
TRASH   ?= $(HOME)/.Trash
VERSION ?= 1.0.0

GOFILES = $(shell find . -name '*.go' -not -path './.*') go.mod go.sum $(wildcard internal/render/*.kage)

.PHONY: help run build app dist install uninstall test e2e check screenshot art clean

help:
	@echo "make run          play Hush without installing it"
	@echo "make install      put Hush.app in $(APPDIR)  (macOS)"
	@echo "make uninstall    move it to the Trash; your records are kept"
	@echo "make test         run the tests"
	@echo
	@echo "For development: build, app, dist, e2e, check, screenshot, art, clean"

run: build/hush
	./build/hush

build: build/hush

build/hush: $(GOFILES)
	@command -v go >/dev/null || { echo "Hush needs Go to build. Get it from https://go.dev/dl or run: brew install go"; exit 1; }
	@mkdir -p build
	go build -trimpath -ldflags "-s -w -X main.Version=$(VERSION)" -o $@ .

# Build Hush.app: the program, its icon in every size, and a local signature.
app: build/hush
	@[ "$$(uname)" = Darwin ] || { echo "Hush.app is for macOS. On Linux, use: make run"; exit 1; }
	@packaging/app.sh build/hush $(VERSION) build/Hush.app
	@echo "Built build/Hush.app"

# Make the downloads for a release in dist/VERSION: a Mac app for Apple Silicon
# and Intel, and Linux programs for x86-64 and ARM. Runs on macOS.
dist:
	packaging/dist.sh $(VERSION)

# Safe to run again: it updates the installed app and leaves settings alone.
install: app
	@mkdir -p "$(APPDIR)"
	@ditto build/Hush.app "$(APPDIR)/Hush.app"
	@echo "Installed. Open Hush from $(APPDIR) or with Spotlight."

uninstall:
	@[ -d "$(APPDIR)/Hush.app" ] || { echo "Hush isn't in $(APPDIR)."; exit 1; }
	@mv "$(APPDIR)/Hush.app" "$(TRASH)/Hush $$(date +%Y-%m-%d-%H%M%S).app"
	@echo "Moved Hush to the Trash."
	@echo "Your settings and records are still in ~/Library/Application Support/Hush. Delete that folder to forget them."

# No window, no speakers and no real settings file: the tests use temporary ones.
test:
	go test ./...

# Start the finished game without a window, play it with real keys, look at
# it and listen to it. The display must be awake.
e2e:
	go run ./tools/e2e

# What to run before a commit.
check:
	@test -z "$$(gofmt -l .)" || { echo "These files need gofmt:"; gofmt -l .; exit 1; }
	go vet ./...
	go test -race ./...

# Run the real app without a window and save the README's pictures. The
# display must be awake.
screenshot:
	go run ./tools/shot -w 1600 -h 1000 -out assets ui:title ui:sing ui:hunted ui:map ui:caught ui:gifts

# Paint the icon, the banner and the social preview.
art:
	go run ./tools/shot -out assets art:icon art:banner art:social-preview

clean:
	rm -rf build
