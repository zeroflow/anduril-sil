# anduril-sil build and test entry points.
# ANDURIL_DIR is the Anduril fork checkout (branch sil-host); build output goes to build/.

ANDURIL_DIR ?= $(HOME)/anduril-fork
BUILD := $(CURDIR)/build

.PHONY: test-c

# C unit tests of the host runtime and the C sim-bus codec against the shared vectors.
test-c:
	$(ANDURIL_DIR)/bin/build-host.sh --test --out $(BUILD)/test-c \
		--vectors $(CURDIR)/protocol/vectors/frames.tsv
