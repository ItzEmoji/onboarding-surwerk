.PHONY: test check-api build dist-all

test:
	go test -race -cover ./...

check-api:
	go test -count=1 -run TestOpenAPI ./internal/web

build:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o out/surrwerk-tickets.exe ./cmd/surrwerk-tickets

dist-all:
	go run ./tools/dist
