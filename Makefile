BIN := guaranazal

.PHONY: build run test clean

build:
	go build -trimpath -ldflags "-s -w" -o $(BIN) .

run: build
	./$(BIN) -addr :8080 -db guaranazal.db

test:
	test -z "$$(gofmt -l .)"
	go vet ./...
	go test -race ./...

clean:
	rm -f $(BIN)
