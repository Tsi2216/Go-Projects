.PHONY: verify fmt vet test race api-test load shutdown clean

fmt:
	gofmt -w $$(find cmd internal -name "*.go")

vet:
	go vet ./...

test:
	go test ./...

race:
	go test -race ./...

verify: vet race
	test -z "$$(gofmt -l $$(find cmd internal -name "*.go"))"
	bash scripts/audit.sh

api-test:
	bash scripts/api-smoke.sh

load:
	python3 scripts/load_sanity.py

shutdown:
	bash scripts/shutdown_probe.sh

clean:
	rm -rf uploads coverage.out coverage.html
