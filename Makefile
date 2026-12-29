GO ?= go
PLAKAR ?= plakar
VERSION ?= v0.1.1
GOOS := $(shell go env GOOS)
GOARCH := $(shell go env GOARCH)
all: build
build:
	${GO} build -o sylveImporter ./plugin/importer
	${GO} build -o sylveExporter ./plugin/exporter
package: build
	${PLAKAR} pkg create ./manifest.yaml ${VERSION}
install: package
	${PLAKAR} pkg add -allow-unsigned ./sylve_${VERSION}_${GOOS}_${GOARCH}.ptar
clean:
	rm -f sylveImporter sylveExporter sylve_*.ptar
.PHONY: all build package install clean
