.PHONY: build run-fixture run-proxy test race bench clean

build:
	go build -o bin/rewind ./cmd/rewind
	go build -o bin/fixture ./cmd/fixture

run-fixture:
	go run ./cmd/fixture

run-proxy:
	go run ./cmd/rewind start --target http://127.0.0.1:3000

test:
	go test ./...

race:
	go test -race ./...

bench:
	k6 run benchmarks/load_test.js

clean:
	rm -rf bin/
