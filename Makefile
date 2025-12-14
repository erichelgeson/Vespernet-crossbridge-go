# VesperNet Crossbridge - Cross-platform build Makefile

VERSION := 2.0.3
BINARY := crossbridge
BUILD_DIR := dist
MODULE := github.com/fogWraith/crossbridge-go

# Build flags
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all clean deps windows linux darwin linux-arm64 darwin-arm64

all: windows linux darwin

# Install dependencies
deps:
	go mod tidy
	go mod download

# Development build (current platform)
build: deps
	go build -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY) .

# Run locally
run: deps
	go run .

# Run headless
run-headless: deps
	go run . --headless

# Windows AMD64
windows: deps
	@echo "Building for Windows AMD64..."
	@mkdir -p $(BUILD_DIR)
	GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC=x86_64-w64-mingw32-cc \
		go build -ldflags="$(LDFLAGS) -H windowsgui" \
		-o $(BUILD_DIR)/$(BINARY)-windows-amd64.exe .
	@echo "Built: $(BUILD_DIR)/$(BINARY)-windows-amd64.exe"

# Windows AMD64 (console version for debugging)
windows-console: deps
	@echo "Building for Windows AMD64 (console)..."
	@mkdir -p $(BUILD_DIR)
	GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC=x86_64-w64-mingw32-cc \
		go build -ldflags="$(LDFLAGS)" \
		-o $(BUILD_DIR)/$(BINARY)-windows-amd64-console.exe .
	@echo "Built: $(BUILD_DIR)/$(BINARY)-windows-amd64-console.exe"

# Linux AMD64
linux: deps
	@echo "Building for Linux AMD64..."
	@mkdir -p $(BUILD_DIR)
	GOOS=linux GOARCH=amd64 CGO_ENABLED=1 \
		go build -ldflags="$(LDFLAGS)" \
		-o $(BUILD_DIR)/$(BINARY)-linux-amd64 .
	@echo "Built: $(BUILD_DIR)/$(BINARY)-linux-amd64"

# Linux ARM64
linux-arm64: deps
	@echo "Building for Linux ARM64..."
	@mkdir -p $(BUILD_DIR)
	GOOS=linux GOARCH=arm64 CGO_ENABLED=1 CC=aarch64-linux-gnu-gcc \
		go build -ldflags="$(LDFLAGS)" \
		-o $(BUILD_DIR)/$(BINARY)-linux-arm64 .
	@echo "Built: $(BUILD_DIR)/$(BINARY)-linux-arm64"

# macOS AMD64 (requires macOS or fyne-cross with Docker)
darwin-amd64: deps
	@echo "Building for macOS AMD64..."
	@echo "Note: Cross-compiling for macOS from Linux requires the macOS SDK."
	@echo "      Use 'make fyne-cross-darwin' with Docker, or build on macOS."
	@mkdir -p $(BUILD_DIR)
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=1 \
		go build -ldflags="$(LDFLAGS)" \
		-o $(BUILD_DIR)/$(BINARY)-darwin-amd64 .
	@echo "Built: $(BUILD_DIR)/$(BINARY)-darwin-amd64"

# macOS ARM64 (Apple Silicon, requires macOS or fyne-cross with Docker)
darwin-arm64: deps
	@echo "Building for macOS ARM64..."
	@echo "Note: Cross-compiling for macOS from Linux requires the macOS SDK."
	@echo "      Use 'make fyne-cross-darwin' with Docker, or build on macOS."
	@mkdir -p $(BUILD_DIR)
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 \
		go build -ldflags="$(LDFLAGS)" \
		-o $(BUILD_DIR)/$(BINARY)-darwin-arm64 .
	@echo "Built: $(BUILD_DIR)/$(BINARY)-darwin-arm64"

# macOS Universal (requires both darwin builds on macOS)
darwin: darwin-amd64 darwin-arm64
	@echo "Creating macOS Universal binary..."
	@if command -v lipo >/dev/null 2>&1; then \
		lipo -create -output $(BUILD_DIR)/$(BINARY)-darwin-universal \
			$(BUILD_DIR)/$(BINARY)-darwin-amd64 \
			$(BUILD_DIR)/$(BINARY)-darwin-arm64; \
		echo "Built: $(BUILD_DIR)/$(BINARY)-darwin-universal"; \
	else \
		echo "lipo not available (not on macOS), skipping universal binary"; \
	fi

# Native build for current platform
native: deps
	@echo "Building for current platform..."
	@mkdir -p $(BUILD_DIR)
	go build -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY) .
	@echo "Built: $(BUILD_DIR)/$(BINARY)"

# Clean build artifacts
clean:
	rm -rf $(BUILD_DIR)
	go clean

# Run tests
test:
	go test -v ./...

# Check for issues
vet:
	go vet ./...

# Format code
fmt:
	go fmt ./...

# Install fyne-cross for easier cross-compilation
install-fyne-cross:
	go install github.com/fyne-io/fyne-cross@latest

# Cross-compile using fyne-cross (requires Docker)
fyne-cross-windows:
	fyne-cross windows -arch=amd64 -output $(BINARY)

fyne-cross-linux:
	fyne-cross linux -arch=amd64 -output $(BINARY)

fyne-cross-darwin:
	fyne-cross darwin -arch=amd64,arm64 -output $(BINARY)

fyne-cross-all: fyne-cross-windows fyne-cross-linux fyne-cross-darwin

# Package for distribution
package: all
	@echo "Creating distribution packages..."
	@mkdir -p $(BUILD_DIR)/release
	@cd $(BUILD_DIR) && \
		if [ -f $(BINARY)-windows-amd64.exe ]; then \
			zip release/$(BINARY)-$(VERSION)-windows-amd64.zip $(BINARY)-windows-amd64.exe; \
		fi && \
		if [ -f $(BINARY)-linux-amd64 ]; then \
			tar czf release/$(BINARY)-$(VERSION)-linux-amd64.tar.gz $(BINARY)-linux-amd64; \
		fi && \
		if [ -f $(BINARY)-darwin-universal ]; then \
			tar czf release/$(BINARY)-$(VERSION)-darwin-universal.tar.gz $(BINARY)-darwin-universal; \
		fi
	@echo "Packages created in $(BUILD_DIR)/release/"

help:
	@echo "VesperNet Crossbridge Build System"
	@echo ""
	@echo "Usage: make [target]"
	@echo ""
	@echo "Targets:"
	@echo "  all              Build for Windows, Linux, and macOS"
	@echo "  native           Build for current platform"
	@echo "  windows          Build for Windows AMD64"
	@echo "  windows-console  Build Windows with console (for debugging)"
	@echo "  linux            Build for Linux AMD64"
	@echo "  linux-arm64      Build for Linux ARM64"
	@echo "  darwin           Build for macOS (AMD64 + ARM64)"
	@echo "  darwin-amd64     Build for macOS AMD64"
	@echo "  darwin-arm64     Build for macOS ARM64 (Apple Silicon)"
	@echo "  deps             Download dependencies"
	@echo "  run              Run the application"
	@echo "  run-headless     Run in headless/CLI mode"
	@echo "  test             Run tests"
	@echo "  clean            Clean build artifacts"
	@echo "  package          Create distribution packages"
	@echo ""
	@echo "Cross-compilation with fyne-cross (requires Docker):"
	@echo "  install-fyne-cross  Install fyne-cross tool"
	@echo "  fyne-cross-all      Build all platforms with fyne-cross"
