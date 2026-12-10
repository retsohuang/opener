NAME := opener
DIST_DIR := dist
GO ?= go
VERSION ?= $(shell git describe --tags --always --dirty)

PLATFORM ?= local
DOCKER ?= DOCKER_BUILDKIT=1 docker

.PHONY: build
build:
	$(DOCKER) build --target bin --output $(DIST_DIR) --platform $(PLATFORM) .

TOOLS_BIN_DIR := $(CURDIR)/hack/tools/bin
$(shell mkdir -p $(TOOLS_BIN_DIR))

# renovate: datasource=github-releases depName=goreleaser/goreleaser
GORELEASER_VERSION ?= v2.8.1
GORELEASER := $(TOOLS_BIN_DIR)/goreleaser

$(GORELEASER):
	GOBIN=$(TOOLS_BIN_DIR) $(GO) install github.com/goreleaser/goreleaser/v2@$(GORELEASER_VERSION)

.PHONY: build-cross
build-cross: $(GORELEASER)
	$(GORELEASER) build --snapshot --clean

.PHONY: test
test:
	$(DOCKER) build --target test .

.PHONY: lint
lint:
	$(DOCKER) build --target lint .

.PHONY: dist
dist: $(GORELEASER)
	$(GORELEASER) release --clean --skip=publish --snapshot

.PHONY: release
release: $(GORELEASER)
	$(GORELEASER) release --clean --skip=validate

# The macOS app icon, built from the logo on a transparent square. macOS only:
# it needs sips and iconutil.
ICONSET := $(DIST_DIR)/opener.iconset
ICON_BASE := $(DIST_DIR)/opener-icon-base.png

.PHONY: icon
icon:
	mkdir -p $(ICONSET)
	sips -p 240 240 sennuki.png --out $(ICON_BASE)
	sips -z 1024 1024 $(ICON_BASE) --out $(ICON_BASE)
	for size in 16 32 128 256 512; do \
		sips -z $$size $$size $(ICON_BASE) --out $(ICONSET)/icon_$${size}x$${size}.png; \
		sips -z $$((size * 2)) $$((size * 2)) $(ICON_BASE) --out $(ICONSET)/icon_$${size}x$${size}@2x.png; \
	done
	iconutil -c icns $(ICONSET) -o macos/opener.icns

.PHONY: clean
clean: clean-tools clean-dist

.PHONY: clean-tools
clean-tools:
	rm -rf $(TOOLS_BIN_DIR)

.PHONY: clean-dist
clean-dist:
	rm -rf $(DIST_DIR)
