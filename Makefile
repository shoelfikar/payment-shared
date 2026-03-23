BUF = go run github.com/bufbuild/buf/cmd/buf@v1.76.0

.PHONY: test lint vuln proto

test:
	go test -race ./...

lint:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	go vet ./...
	$(BUF) lint
	$(BUF) format -d --exit-code
	@out=$$(mktemp -d) && $(BUF) generate -o $$out && diff -r gen $$out/gen; status=$$?; rm -rf $$out; exit $$status

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

# Run after every change in proto/. gen/ is committed.
proto:
	$(BUF) format -w
	$(BUF) lint
	$(BUF) generate
