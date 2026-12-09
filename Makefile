# mesh-node — Makefile

OUT_DIR     := bin
LDFLAGS     := -s -w -X main.version=$(shell git describe --always --dirty 2>/dev/null || echo dev)

.PHONY: all build build-cli build-tray test lint fmt clean build-all run run-cli run-tray

all: build

# Builds both binaries by default.
build: build-cli build-tray

build-cli:
	@mkdir -p $(OUT_DIR)
	go build -ldflags="$(LDFLAGS)" -o $(OUT_DIR)/relay-node ./cmd/relay-node
	@echo "→ $(OUT_DIR)/relay-node (CLI headless)"

build-tray:
	@mkdir -p $(OUT_DIR)
	go build -ldflags="$(LDFLAGS)" -o $(OUT_DIR)/relay-node-tray ./cmd/relay-node-tray
	@echo "→ $(OUT_DIR)/relay-node-tray (menu bar tray + start at login)"

run: run-tray

run-tray: build-tray
	./$(OUT_DIR)/relay-node-tray

run-cli: build-cli
	./$(OUT_DIR)/relay-node

# macOS: packages NeoMambiMeshNode.app with the Info.plist macOS needs to show
# the Bluetooth permission prompt and list the app in
# Settings → Privacy & Security → Bluetooth.
.PHONY: bundle bundle-open
bundle:
	./scripts/package-macos.sh
bundle-open:
	./scripts/package-macos.sh --open

test:
	go test ./...

lint:
	go vet ./...
	@command -v staticcheck >/dev/null 2>&1 && staticcheck ./... || echo "staticcheck not installed (optional)"

fmt:
	gofmt -w .

clean:
	rm -rf $(OUT_DIR)

# ── Cross-compile ──────────────────────────────────────────────────────
# NOTE: cgo targets (CoreBluetooth on macOS) do not cross-compile. Build them
# natively; Linux and Windows are pure Go (see build.sh).

build-all:
	@mkdir -p $(OUT_DIR)
	GOOS=linux   GOARCH=amd64 CGO_ENABLED=1 go build -ldflags="$(LDFLAGS)" \
		-o $(OUT_DIR)/relay-node-linux-amd64   ./cmd/relay-node || \
		echo "skip linux-amd64 (needs linux native env)"
	GOOS=linux   GOARCH=arm64 CGO_ENABLED=1 go build -ldflags="$(LDFLAGS)" \
		-o $(OUT_DIR)/relay-node-linux-arm64   ./cmd/relay-node || \
		echo "skip linux-arm64 (needs cross-toolchain)"
	GOOS=darwin  GOARCH=arm64 CGO_ENABLED=1 go build -ldflags="$(LDFLAGS)" \
		-o $(OUT_DIR)/relay-node-darwin-arm64  ./cmd/relay-node || \
		echo "skip darwin-arm64 (needs macOS native env)"
	GOOS=windows GOARCH=amd64                go build -ldflags="$(LDFLAGS)" \
		-o $(OUT_DIR)/relay-node-windows-amd64.exe ./cmd/relay-node || \
		echo "skip windows-amd64"
	@ls -lh $(OUT_DIR) 2>/dev/null || true
