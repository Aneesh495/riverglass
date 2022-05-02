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
