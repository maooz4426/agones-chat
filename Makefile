.PHONY: build test vet clean

build:
	go build -o bin/server ./cmd/server
	go build -o bin/api ./cmd/api
	go build -o bin/chat ./cmd/client

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -rf bin
