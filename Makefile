BINARY_NAME=velo
SOURCE_DIR=./cmd/velo
VERSION=$(shell git describe --tags --always)
COMMIT=$(shell git rev-parse --short HEAD)
LDFLAGS=-ldflags "-X main.Version=$(VERSION) -X main.Commit=$(COMMIT)"

.PHONY: all build release release_upx clean

all: build

build:
	go build $(LDFLAGS) -o $(BINARY_NAME) $(SOURCE_DIR)

release:
	# -s: disable symbol table
	# -w: disable DWARF generation
	go build -ldflags="-s -w -X main.Version=$(VERSION) -X main.Commit=$(COMMIT)" -o $(BINARY_NAME) $(SOURCE_DIR)

release_upx: release
	upx --best --lzma $(BINARY_NAME)

clean:
	rm -f $(BINARY_NAME)

