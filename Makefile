.PHONY: server-fmt server-vet server-lint server-test server-test-arch server-validate-data server-check server-run

GOLANGCI_LINT := $(shell command -v golangci-lint 2>/dev/null || echo "$$(go env GOPATH)/bin/golangci-lint")

server-fmt:
	@cd server && test -z "$$(gofmt -l .)" || (echo "Run 'gofmt -w server/' to format:" && gofmt -l . && exit 1)

server-vet:
	cd server && go vet ./...

server-lint:
	@if [ -x "$(GOLANGCI_LINT)" ]; then \
		cd server && "$(GOLANGCI_LINT)" run ./...; \
	else \
		echo "golangci-lint not found (checked PATH and $$(go env GOPATH)/bin); run 'go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest'" && exit 1; \
	fi

server-test:
	cd server && go test -race -count=1 ./...

server-test-arch:
	cd server && go test -v ./internal -run TestArchitectureBoundaries

server-validate-data:
	cd server && go test -v ./internal/game/stage -run TestDataIntegrity

server-check: server-fmt server-vet server-lint server-test-arch server-validate-data server-test

server-run:
	cd server && go run ./cmd/server
