export GOCACHE := $(CURDIR)/build/go-cache
export GOTMPDIR := $(CURDIR)/build/tmp
export GOTOOLCHAIN := local
export GOTELEMETRY := off

BIN := build/riverglass
GO_SOURCES := $(shell find cmd poker internal smallgame -name '*.go')
MODEL ?= build/model.json
REPLAY ?=

.PHONY: bootstrap doctor build test data demo bench stress docs acceptance verify release web serve variants rules-check equity-check solve-small train arena replay poker-demo vet
bootstrap: doctor build
doctor:
	go version
	node --version
	tsc --version
	python3 --version
	dot -V
	uname -a
	python3 scripts/storage.py
build: $(BIN) web
build/tmp:
	mkdir -p $@
$(BIN): $(GO_SOURCES) go.mod | build/tmp
	python3 scripts/storage.py 268435456
	go build -o $@ ./cmd/riverglass
test: | build/tmp
	go test ./...
vet: | build/tmp
	go vet ./...
web:
	tsc -p web/tsconfig.json
	cp web/index.html web/style.css web/dist/
data: variants
serve: build $(MODEL)
	$(BIN) serve --model "$(MODEL)"
variants: $(BIN)
	$(BIN) variants
rules-check: | build/tmp
	RIVERGLASS_EXHAUSTIVE=1 go test -count=1 -v ./poker -run 'TestFive|TestBadugi|TestLow|TestEachProfile|TestOmaha|TestStreet|TestDraw|TestSplit'
equity-check: $(BIN)
	go test -count=1 -v ./poker -run 'TestJoint|TestRepresentative|TestIncrement'
	$(BIN) equity --in examples/weighted-holdem.json
solve-small: $(BIN)
	$(BIN) solve-small --iterations 25000
$(MODEL): $(BIN)
	$(BIN) train --hands 800 --seed 1301 --out "$@"
train: $(MODEL)
arena: $(MODEL)
	$(BIN) arena --model "$(MODEL)" --pairs 100 > build/arena-diagnostic.jsonl
replay: $(BIN)
	@test -n "$(REPLAY)" || (echo "Set REPLAY to a privileged replay JSON file"; exit 1)
	$(BIN) replay --in "$(REPLAY)"
poker-demo: $(MODEL)
	$(BIN) demo --model "$(MODEL)" --out build/demo-8-game.json
	$(BIN) demo --model "$(MODEL)" --rotation horse --out build/demo-horse.json
	$(BIN) demo --model "$(MODEL)" --rotation dealers-choice --out build/demo-dealers-choice.json
demo: poker-demo equity-check
bench: arena solve-small
stress: rules-check
docs:
	@echo "Documentation is available in docs/; diagram and link checks are pending."
acceptance verify release:
	@echo "The full evidence pipeline and release remain pending. See docs/BUILD_STATUS.md."
	@false
