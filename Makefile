.PHONY: test vet clean

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -rf bin
