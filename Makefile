# Build govi binaries with git-derived version metadata.
VERSION_LDFLAGS := $(shell ./scripts/version-ldflags.sh)
OS := $(shell uname -s)

all: engine/version.go build

engine/version.go: engine/version.gox Version
	sed < engine/version.gox "s/{{VERSION}}/govi-$(shell cat Version)/" > engine/version.go

COVER_PROFILE ?= cover.out
COVER_HTML ?= cover.html
# gui/bridge is cgo (//export); its profile breaks go tool cover.
COVER_PKGS := $(shell go list ./... | grep -v '/gui/bridge$$')

.PHONY: build govi test coverage coverage-report coverage-html release tag push-tag

ifeq ($(OS),Darwin)
build: govi gui/build/GoVi.app

# Build the govi CLI: one slice per arch in GOVI_ARCHS (defined in gui/govi.mk),
# lipo'd into a single binary (universal when more than one arch).
govi:
	$(MAKE) engine/version.go
	@set -e; slices=""; \
	for arch in $(GOVI_ARCHS); do \
	  case $$arch in \
	    arm64)  goarch=arm64 ;; \
	    x86_64) goarch=amd64 ;; \
	    *) echo "Makefile: unsupported GOVI_ARCHS entry '$$arch'" >&2; exit 1 ;; \
	  esac; \
	  out=cmd/govi/govi-$$arch; \
	  MACOSX_DEPLOYMENT_TARGET=$(GOVI_MACOS_MIN) \
	  CGO_ENABLED=1 GOARCH=$$goarch CC="clang -arch $$arch -mmacosx-version-min=$(GOVI_MACOS_MIN)" \
	    go build -ldflags "$(VERSION_LDFLAGS)" -o $$out ./cmd/govi; \
	  slices="$$slices $$out"; \
	done; \
	lipo -create $$slices -output govi; \
	rm -f $$slices

include gui/govi.mk

gui/build/GoVi.app: engine/version.go govi-app
else

build: govi

govi:
	$(MAKE) engine/version.go
	go build -ldflags "$(VERSION_LDFLAGS)" -o $@ ./cmd/govi
endif

test: engine/version.go
	go test ./...

# coverage runs all tests and writes $(COVER_PROFILE). coverage-report prints
# per-function totals; coverage-html writes an interactive report.
coverage: $(COVER_PROFILE)
	@go tool cover -func=$(COVER_PROFILE) | tail -1

$(COVER_PROFILE):
	go test $(COVER_PKGS) -coverprofile=$(COVER_PROFILE) -covermode=atomic

coverage-report: $(COVER_PROFILE)
	go tool cover -func=$(COVER_PROFILE)

coverage-html: $(COVER_PROFILE)
	go tool cover -html=$(COVER_PROFILE) -o $(COVER_HTML)
	./scripts/cover-html-light.sh $(COVER_HTML)
	@echo "Wrote $(COVER_HTML)"

IDIR=$(HOME)/bin
install: $(IDIR)/govi

$(IDIR)/govi: govi
	cp $< $@

ifeq ($(OS),Darwin)
install: $(IDIR)/GoVi.app

# ditto after rm -rf: cp -r into an existing .app nest a second bundle
# (~/bin/GoVi.app/GoVi.app) and leave the outer app without Resources/.
LSREGISTER = /System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister
$(IDIR)/GoVi.app: gui/build/GoVi.app $(GOVI_ICNS)
	rm -rf $@
	ditto gui/build/GoVi.app $@

# No longer register
#	$(LSREGISTER) -f $@   # register file types + the govi:// URL scheme
endif

# release: build a signed macOS .dmg for upload to a GitHub release. The styled
# image holds the GoVi.app bundle, the govi CLI, and /Applications +
# /usr/local/bin symlinks to drag each onto, over a background that arrows each
# item to its destination (built with dmgbuild; see scripts/dmg/). The version
# comes from the Version file, the architectures from RELEASE_ARCHS.
#
# Default builds are ad-hoc signed: runnable locally, but a download is
# quarantined and must be de-quarantined by hand. Pass a Developer ID to get a
# hardened-runtime, notarized, stapled image that opens with no user fiddling:
#
#   make release \
#     CODESIGN_IDENTITY="Developer ID Application: Name (TEAMID)" \
#     NOTARY_PROFILE=govi-notary
#
# NOTARY_PROFILE names a stored `xcrun notarytool store-credentials` profile.
#
# Version is the single source of truth (the same file drives engine/version.go
# and scripts/version-ldflags.sh); tag the tree with that value prefixed by 'v'.
RELEASE_VERSION   ?= $(shell cat Version)
# Architectures in the release. Universal (Intel + Apple Silicon, macOS 13+) by
# default; set RELEASE_ARCHS=arm64 for a native-only build.
RELEASE_ARCHS     ?= arm64 x86_64
# "universal" for a fat binary, otherwise the lone arch name.
RELEASE_ARCH_LABEL := $(if $(filter-out 1,$(words $(RELEASE_ARCHS))),universal,$(RELEASE_ARCHS))
RELEASE_DMG       := gui/build/GoVi-$(RELEASE_VERSION)-macos-$(RELEASE_ARCH_LABEL).dmg
CODESIGN_IDENTITY ?= -
NOTARY_PROFILE    ?= govi-notary

ifeq ($(OS),Darwin)
release:
	$(MAKE) govi gui/build/GoVi.app GOVI_ARCHS="$(RELEASE_ARCHS)"
	APP=gui/build/GoVi.app CLI=govi DMG=$(RELEASE_DMG) \
	VOLNAME="GoVi $(RELEASE_VERSION)" IDENTITY="$(CODESIGN_IDENTITY)" \
	NOTARY_PROFILE="$(NOTARY_PROFILE)" ./scripts/macos-release.sh
else
release:
	@echo "make release: the .dmg can only be built on macOS" >&2; exit 1
endif

# tag: create the annotated git tag v<Version> for the current commit. Fails if
# that tag already exists (bump the Version file first).
tag:
	@v="v$(RELEASE_VERSION)"; \
	if git rev-parse -q --verify "refs/tags/$$v" >/dev/null; then \
		echo "tag $$v already exists; bump the Version file first" >&2; exit 1; \
	fi; \
	git tag -a "$$v" -m "GoVi $(RELEASE_VERSION)" && echo "tagged $$v"

# push-tag: push the v<Version> tag to origin (tags are not pushed by a plain
# `git push`). Fails if the tag does not exist locally yet (run `make tag` first).
push-tag:
	@v="v$(RELEASE_VERSION)"; \
	if ! git rev-parse -q --verify "refs/tags/$$v" >/dev/null; then \
		echo "tag $$v does not exist; run 'make tag' first" >&2; exit 1; \
	fi; \
	git push origin "$$v" && echo "pushed $$v"

# clean leaves engine/version.go, which is checked in so that a plain go build
# works; make rewrites it when Version changes.
clean:
	rm -rf govi gui/build cmd/govi/govi
	rm -f $(COVER_PROFILE) $(COVER_HTML)
