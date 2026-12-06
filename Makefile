.PHONY: build run test vet fmt install check upgrade clean

build:
	mkdir -p bin
	go build -trimpath -o bin/GoTrade ./cmd/gotrade

run:
	go run ./cmd/gotrade

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal

install:
	./install.sh

check:
	./run.sh --check

upgrade:
	./update.sh

clean:
	rm -rf bin .gotrade
