# SPDX-License-Identifier: GPL-3.0-or-later
# anduril-sil build and test entry points (README.md).
# Firmware comes from the fork commit pinned in anduril.lock (bin/build-fw.sh);
# ANDURIL_DIR overrides the fork checkout. Build output goes to build/.

TARGET ?= hank/emisar-d3aa

.PHONY: asil fw fw-ubsan test-c test e2e check-avr

# the asil command line
asil:
	go build -o build/asil ./cmd/asil

# host firmware for TARGET, plain and with UBSan
fw:
	bin/build-fw.sh $(TARGET)

fw-ubsan:
	bin/build-fw.sh $(TARGET) --ubsan

# the fork's C unit tests and the C codec against protocol/vectors/frames.tsv
test-c:
	bin/build-fw.sh --test

# Go unit tests (codec, lockstep session, scenario driver) against the fake firmware
test:
	go vet ./...
	go test -count=1 $$(go list ./... | grep -v /e2e)

# end-to-end scenarios against the real firmware
# -timeout: on a slow CI runner the set takes longer than go test's default of 10 minutes
e2e:
	go test -count=1 -timeout 20m ./e2e/...

# the AVR hex of TARGET is byte-identical between trunk and the lock commit
check-avr:
	bin/check-avr-identical.sh $(TARGET)
