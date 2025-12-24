BINARY_NAME=drmap
SOURCE_DIR=./cmd/drmap

.PHONY: all build release clean

all: build

build:
	go build -o $(BINARY_NAME) $(SOURCE_DIR)

release:
	# -s: disable symbol table
	# -w: disable DWARF generation
	go build -ldflags="-s -w" -o $(BINARY_NAME) $(SOURCE_DIR)
	upx --best --lzma $(BINARY_NAME)

clean:
	rm -f $(BINARY_NAME)
