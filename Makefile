.PHONY: build test run tidy

build:
	go build ./...

test:
	go test ./...

run:
	go run ./cmd/payroll

tidy:
	go mod tidy
