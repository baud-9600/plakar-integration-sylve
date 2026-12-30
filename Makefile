GO=go
EXT=

PLAKAR  ?= plakar
VERSION ?= v0.1.7

GOOS   := $(shell go env GOOS)
GOARCH := $(shell go env GOARCH)
PTAR   := sylve_$(VERSION)_$(GOOS)_$(GOARCH).ptar

all: build

build:
	${GO} build -v -o sylveImporter${EXT} ./plugin/importer
	${GO} build -v -o sylveExporter${EXT} ./plugin/exporter
	${GO} build -v -o sylveInventory${EXT} ./plugin/inventory

test:
	${GO} vet ./...
	${GO} test -race ./...

package: build
	rm -f $(PTAR)
	$(PLAKAR) pkg create ./manifest.yaml $(VERSION)

uninstall:
	-$(PLAKAR) pkg rm sylve

install: package
	$(PLAKAR) pkg add -allow-unsigned ./$(PTAR)

reinstall: uninstall install

clean:
	rm -f sylveImporter sylveExporter sylveInventory sylve_*.ptar

.PHONY: all build test package uninstall install reinstall clean
