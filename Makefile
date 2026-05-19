.PHONY: build test vet clean run

build:
	go build -o bin/zhabadz ./cmd/zhabadz/

test:
	go test ./... -v

vet:
	go vet ./...

clean:
	rm -rf bin/ zhabadz.db audio_data/

run: build
	./bin/zhabadz serve

all: vet test build
