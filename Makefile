export GOCACHE := $(CURDIR)/build/go-cache
export GOTOOLCHAIN := local
export GOTELEMETRY := off

.PHONY: bootstrap doctor build test
bootstrap: doctor
doctor:
	go version
	node --version
	tsc --version
	df -k .
build:
	go build ./...
test:
	go test ./...

.PHONY: web serve
web:
	tsc -p web/tsconfig.json
	cp web/index.html web/style.css web/dist/
serve: web build/riverglass
	build/riverglass serve
build/riverglass: $(shell find cmd poker internal -name '*.go') go.mod
	mkdir -p build
	go build -o $@ ./cmd/riverglass
