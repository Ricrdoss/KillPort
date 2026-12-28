.PHONY: build install run test race lint check
build:
	go build -trimpath -o bin/killport$(shell go env GOEXE) ./cmd/killport
install:
	go install -trimpath ./cmd/killport
run:
	go run ./cmd/killport
test:
	go test ./...
race: export CGO_ENABLED=1
race:
	go test -race ./...
lint:
	golangci-lint run ./...
check: test race lint build
	@unformatted=$$(gofmt -l .) && test -z "$$unformatted" || { gofmt -l .; exit 1; }
	go mod tidy -diff
	go vet ./...
