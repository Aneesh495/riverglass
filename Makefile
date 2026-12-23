export GOCACHE := $(CURDIR)/build/go-cache
export GOTMPDIR := $(CURDIR)/build/tmp
export GOTOOLCHAIN := local
export GOTELEMETRY := off

BIN := build/riverglass
GO_SOURCES := $(shell find cmd poker internal smallgame -name '*.go')
MODEL ?= build/model.json
REPLAY ?=
PROFILE ?= diagnostic
RUN_ID ?=
EVIDENCE ?=

.PHONY: bootstrap doctor build test data demo bench stress docs acceptance verify release web serve variants rules-check equity-check equity-coverage solve-small train arena replay poker-demo vet smoke browser-smoke package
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
	python3 -B scripts/test_storage.py
	python3 -B scripts/test_evidence_files.py
	python3 -B scripts/test_smoke_server.py
vet: | build/tmp
	go vet ./...
web:
	tsc -p web/tsconfig.json
	cp web/index.html web/style.css web/dist/
smoke: build
	$(BIN) --help
	$(BIN) equity --help
	! $(BIN) equity --not-a-real-option
	python3 -B scripts/smoke_http.py
browser-smoke: build
	$(BIN) --help
	$(BIN) equity --help
	! $(BIN) equity --not-a-real-option
	python3 -B scripts/smoke_browser.py
data: variants
serve: build $(MODEL)
	$(BIN) serve --model "$(MODEL)"
variants: $(BIN)
	$(BIN) variants
rules-check: | build/tmp
	RIVERGLASS_EXHAUSTIVE=1 go test -count=1 -v ./poker -run 'TestFive|TestBadugi|TestLow|TestEachProfile|TestOmaha|TestStreet|TestDraw|TestSplit|TestFolded|TestFixed|TestStud|TestLedger|TestShowdown'
equity-check: $(BIN)
	go test -count=1 -v ./poker -run 'TestJoint|TestRepresentative|TestIncrement|TestExactFinalDraw|TestOffTree|TestAnalysisCancellation|TestICMAction|TestRecycledAction'
	$(BIN) equity --in examples/weighted-holdem.json
equity-coverage: | build/tmp
	RIVERGLASS_TRACE_EQUITY=1 go test -count=1 -v ./poker -run '^TestSampledShareCoverageAcrossFamilies$$'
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
	python3 -B scripts/check_docs.py
acceptance: build
	python3 -B scripts/campaign.py --run-id "$(RUN_ID)" --profile "$(PROFILE)"
verify: $(BIN)
	python3 -B scripts/verify_evidence.py --expected "$$(git rev-parse HEAD)" --bundle "$(EVIDENCE)"
package: web | build/tmp
	python3 scripts/storage.py 268435456
	go build -o $(BIN) ./cmd/riverglass
	python3 -B scripts/package_workbench.py
release:
	@echo "Release requires a passing full evidence campaign."
	@false
