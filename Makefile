.PHONY: assets build test typecheck check

assets:
	go generate ./web

build: assets
	go build -buildvcs=false -o dtp ./cmd/dtp

test: assets
	go test ./...

typecheck:
	npm run typecheck

check: typecheck test
