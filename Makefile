.PHONY: build test vet

build:
	go build -o bin/abyss ./cmd/abyss

vet:
	go vet ./...

test: vet
	go test ./...
