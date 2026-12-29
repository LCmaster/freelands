.PHONY: server-fmt server-vet server-lint server-test server-test-arch server-validate-data server-check server-run

server-fmt:
	@cd server && test -z "$$(gofmt -l .)" || (echo "Run 'gofmt -w server/' to format:" && gofmt -l . && exit 1)

server-vet:
	cd server && go vet ./...

server-lint:
	@if command -v golangci-lint >/dev/null 2>&1; then \
		cd server && golangci-lint run; \
	else \
		echo "golangci-lint not installed; running go vet instead"; \
		cd server && go vet ./...; \
	fi

server-test:
	cd server && go test -race -count=1 ./...

server-test-arch:
	cd server && go test -v ./internal -run TestArchitectureBoundaries

server-validate-data:
	cd server && go test -v ./internal/game/stage -run TestDataIntegrity

server-check: server-fmt server-vet server-test

server-run:
	cd server && go run ./cmd/server
