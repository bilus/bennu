# The command that opens a URL in the browser.
OPEN ?= $(shell command -v open || command -v xdg-open)
COUNTER = counters/demo
PORTS = 4030 4031 4032

# run starts three replicas and opens one counter in a page of each. Ctrl-C stops all.
.PHONY: run
run: generate
	@trap 'kill 0' INT TERM EXIT; \
	for replica in 0 1 2; do go run . -replica $$replica & done; \
	for port in $(PORTS); do until curl -s -o /dev/null http://127.0.0.1:$$port/; do sleep 0.2; done; done; \
	for port in $(PORTS); do $(OPEN) http://127.0.0.1:$$port/$(COUNTER); done; \
	wait

# generate writes the Go files of the templates, which git ignores.
.PHONY: generate
generate:
	cd ../.. && go run ./cmd/bennu examples/counter-nats-actors
