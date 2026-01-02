BINARY_NAME=velo
SOURCE_DIR=./cmd/velo

.PHONY: all build release release_upx clean

all: build

build:
	go build -o $(BINARY_NAME) $(SOURCE_DIR)

release:
	# -s: disable symbol table
	# -w: disable DWARF generation
	go build -ldflags="-s -w" -o $(BINARY_NAME) $(SOURCE_DIR)

release_upx: release
	upx --best --lzma $(BINARY_NAME)

clean:
	rm -f $(BINARY_NAME)

