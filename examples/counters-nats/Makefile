# The command that opens a URL in the browser.
OPEN ?= $(shell command -v open || command -v xdg-open)
COUNTER = counters/demo
A = 127.0.0.1:4020
B = 127.0.0.1:4021

# run starts two replicas and opens one counter in a page of each. Ctrl-C stops both.
.PHONY: run
run: generate
	@trap 'kill 0' INT TERM EXIT; \
	go run . -addr $(A) -cluster 127.0.0.1:4320 & \
	go run . -addr $(B) -cluster 127.0.0.1:4321 -peers 127.0.0.1:4320 & \
	until curl -s -o /dev/null http://$(A)/$(COUNTER) && curl -s -o /dev/null http://$(B)/$(COUNTER); do sleep 0.2; done; \
	$(OPEN) http://$(A)/$(COUNTER); \
	$(OPEN) http://$(B)/$(COUNTER); \
	wait

# generate writes the Go files of the templates, which git ignores.
.PHONY: generate
generate:
	cd ../.. && go run ./cmd/bennu examples/counters-nats
