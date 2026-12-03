# Project paths
SERVICE_DIR := ./cmd/service
APP_DIR := ./cmd/everythingx
CLI_DIR := ./cmd/cli
E2E_TEST_DIR := ./e2eTest
TOOLS_DIR := ./tools
BIN_DIR := ./bin

# Output binaries
SERVICE_BIN := $(BIN_DIR)/everythingxd
APP_BIN := $(BIN_DIR)/everythingx
CLI_BIN := $(BIN_DIR)/ev
E2E_BIN := $(E2E_TEST_DIR)/e2etest

# Tools
GO := go
FYNE := $(shell go env GOPATH)/bin/fyne
NFPM := $(shell go env GOPATH)/bin/nfpm

TARGET_OS := $(shell uname -s | tr '[:upper:]' '[:lower:]')
GOARCH := $(shell go env GOARCH)

# App/package metadata
APP_NAME := EverythingX
APP_ID := com.github.alankk.everythingx
APP_ICON := assets/icons/retina/orange-black/folder-orange-black-512@2x.png
# Default the installer version to the build VERSION; override for one-offs.
PKG_VERSION ?= $(VERSION)
PKG_IDENTIFIER := com.github.alankk.pkg.EverythingX
PKG_OUTPUT ?= EverythingX.pkg

# Build metadata
VERSION ?= $(shell git describe --tags --always --dirty)
COMMIT := $(shell git rev-parse --short HEAD)
BUILD_DATE := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
LDFLAGS := -ldflags "-X github.com/AlanKK/everythingx/internal/version.Version=$(VERSION) -X github.com/AlanKK/everythingx/internal/version.Commit=$(COMMIT) -X github.com/AlanKK/everythingx/internal/version.BuildDate=$(BUILD_DATE)"
TAGS := -tags fts5

.DEFAULT_GOAL := help

help:
	@echo "Available targets:"
	@echo "  Build and test:"
	@echo "    build       Build everythingxd, everythingx and ev into bin/"
	@echo "    test        Run the unit tests"
	@echo "    e2e         Build and run the end-to-end test (sudo on Linux)"
	@echo "    clean       Remove built binaries, packages and test output"
	@echo ""
	@echo "  Install:"
	@echo "    install     Build and install locally, including the background service"
	@echo "    uninstall   Remove a local install"
	@echo ""
	@echo "  Packaging:"
	@echo "    app         Package the GUI with fyne for this OS"
	@echo "    zip         Archive the binaries and install scripts"
	@echo "    pkg         macOS only: build the .pkg installer"
	@echo "    deb         Linux only: build a .deb into bin/"
	@echo "    rpm         Linux only: build an .rpm into bin/"
	@echo "    release     Tag and push a release (TAG=vX.Y.Z[-pre])"

# Build targets
build: $(SERVICE_BIN) $(APP_BIN) $(CLI_BIN)

$(SERVICE_BIN): $(SERVICE_DIR)/*.go
	$(GO) build $(TAGS) $(LDFLAGS) -o $@ ./$(SERVICE_DIR)

$(APP_BIN): $(APP_DIR)/*.go
	CGO_LDFLAGS="-Wl,-w" $(GO) build $(TAGS) $(LDFLAGS) -o $@ ./$(APP_DIR)

$(CLI_BIN): $(CLI_DIR)/main.go
	$(GO) build $(TAGS) $(LDFLAGS) -o $@ $<

$(E2E_BIN): $(E2E_TEST_DIR)/main.go
	$(GO) build $(TAGS) -o $@ $<

# Test targets
ifeq ($(TARGET_OS),linux)
e2e: build $(E2E_BIN)
	sudo $(E2E_BIN)
else
e2e: build $(E2E_BIN)
	$(E2E_BIN)
endif

test:
	$(GO) test $(TAGS) ./... | grep -v "\[no test files\]"

# Install targets
ifeq ($(TARGET_OS),darwin)
install: build app
	sudo ./install-local-macos.sh
else
install: build
	sudo ./install-local-linux.sh
endif

clean:
	rm -f $(BIN_DIR)/*
	rm -f $(SERVICE_DIR)/everythingxd $(APP_DIR)/everythingx $(E2E_TEST_DIR)/e2etest
	rm -f $(TOOLS_DIR)/check-missing-files/check-missing-files $(TOOLS_DIR)/create-db/create-db $(TOOLS_DIR)/scan-disk/scan-disk
	rm -f $(TOOLS_DIR)/benchmark-db/benchmark-db $(TOOLS_DIR)/benchmark-db/benchmark.db
	rm -rf ./everythingx_test/*
	rm -f ./everythingx.zip ./everythingx-linux-*.tar.gz
	rm -f ./EverythingX.pkg ./EverythingX_*.pkg
	rm -rf ./EverythingX.app ./pkgroot ./pkgscripts

ifeq ($(TARGET_OS),darwin)
uninstall:
	sudo ./uninstall.sh
else
uninstall:
	sudo ./uninstall-linux.sh
endif

# Packaging targets
app: build
	$(FYNE) package --release -os $(TARGET_OS) -name $(APP_NAME) -icon $(APP_ICON) -appID $(APP_ID) -executable $(APP_BIN)

ifeq ($(TARGET_OS),darwin)
zip: build app
	zip -r everythingx.zip $(BIN_DIR)/* install-local-macos.sh uninstall.sh EverythingX.app

# Full installer: GUI app + CLI + daemon + launchd service, laid out under a
# staging root so pkgbuild reproduces the same layout install.sh would create.
PKG_ROOT := pkgroot
PKG_SCRIPTS := pkgscripts
pkg: app
	rm -rf $(PKG_ROOT) $(PKG_SCRIPTS)
	mkdir -p $(PKG_ROOT)/Applications \
	         $(PKG_ROOT)/usr/local/bin \
	         $(PKG_ROOT)/Library/LaunchDaemons \
	         $(PKG_ROOT)/usr/local/share/everythingx
	cp -R EverythingX.app $(PKG_ROOT)/Applications/
	cp $(SERVICE_BIN) $(PKG_ROOT)/usr/local/bin/everythingxd
	cp $(CLI_BIN)     $(PKG_ROOT)/usr/local/bin/ev
	chmod +x $(PKG_ROOT)/usr/local/bin/everythingxd $(PKG_ROOT)/usr/local/bin/ev
	cp $(SERVICE_DIR)/com.github.alankk.everythingxd.plist \
	   $(PKG_ROOT)/Library/LaunchDaemons/
	# A template only: the pkg payload is overwritten on upgrade, so
	# postinstall copies it to /usr/local/etc only when no config exists.
	cp package/config/everythingxd-macos.conf \
	   $(PKG_ROOT)/usr/local/share/everythingx/everythingxd.conf.default
	mkdir -p $(PKG_SCRIPTS)
	cp package/scripts/postinstall-macos.sh $(PKG_SCRIPTS)/postinstall
	chmod +x $(PKG_SCRIPTS)/postinstall
	pkgbuild \
		--root $(PKG_ROOT) \
		--scripts $(PKG_SCRIPTS) \
		--identifier $(PKG_IDENTIFIER) \
		--version $(PKG_VERSION) \
		--install-location / \
		$(PKG_OUTPUT)
else
zip: build
	tar czf everythingx-linux-$(GOARCH).tar.gz -C $(BIN_DIR) everythingxd ev && \
	zip -j everythingx-linux-$(GOARCH).tar.gz install-local-linux.sh uninstall-linux.sh cmd/service/everythingxd.service

deb: build
	GOARCH=$(GOARCH) $(NFPM) pkg --packager deb --target $(BIN_DIR)/

rpm: build
	GOARCH=$(GOARCH) $(NFPM) pkg --packager rpm --target $(BIN_DIR)/
endif

# Cut a release by pushing a version tag: make release TAG=v1.1.0
release:
	@test -n "$(TAG)" || { echo "usage: make release TAG=vX.Y.Z[-pre]"; exit 1; }
	./package/release.sh $(TAG)

.PHONY: help build test deps lint install clean uninstall zip package app pkg deb rpm release
