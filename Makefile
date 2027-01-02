# SPDX-License-Identifier: GPL-3.0-or-later
# anduril-sil build and test entry points (README.md).
# Firmware comes from the fork commit pinned in anduril.lock (bin/build-fw.sh);
# ANDURIL_DIR overrides the fork checkout. Build output goes to build/.

TARGET ?= hank/emisar-d3aa

# The name of an e2e test decides its CI job: names that match run in the job
# e2e-golden (make e2e-golden), all others in e2e-rest (make e2e-rest). Both run in parts,
# PART=K/N; without PART, all of the group.
E2E_GOLDEN = Goldens$$|Compare$$
PART ?= 1/1
E2E_REPORT ?= build/e2e-report.json

.PHONY: asil fw fw-ubsan test-c test e2e e2e-golden e2e-rest uitest browser browser-check browser-compare browser-session browser-page browser-firmware check-avr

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

# the browser tests skip themselves without a Chrome; here that is an error
FIND_CHROME = chrome="$${ASIL_CHROME:-$$(command -v google-chrome || command -v chromium || command -v chromium-browser)}"; \
	"$$chrome" --version || { echo "make $@: no Chrome; install google-chrome or set ASIL_CHROME" >&2; exit 1; }; \
	ASIL_CHROME="$$chrome"

# the web page in a headless Chrome
uitest:
	@$(FIND_CHROME) go test -count=1 -tags uitest ./uitest

# emulator and plant as WebAssembly (browser/): one module per chip and the data of the lights, in
# build/browser/site, and with them the page in build/browser/page. Needs Docker, for the pinned Emscripten
browser:
	browser/build.sh
	browser/page.sh

# is the browser core equal to asil? The plant's recorded states, and every suite scenario of every light
# with the same firmware. Then the operations of the page, and the page itself in a headless Chrome. Needs Node and Chrome
browser-check: asil browser
	$(MAKE) browser-compare browser-session browser-page

# The parts of it on a finished `make browser`, for CI. browser-compare: PART=K/N takes some of the lights, and then
# BROWSER_REPORT names the file that says what was compared
browser-compare: asil
	node browser/compare.mjs $(if $(PART),--part $(PART)) $(if $(BROWSER_REPORT),--report $(BROWSER_REPORT))
# the image of every light, one build after the other: the tests read them
browser-firmware:
	for t in $$(node -p 'JSON.parse(fs.readFileSync("build/browser/site/data.json")).lights.map((l) => l.target).join(" ")'); do \
	    bin/build-fw.sh $$t --backend yasimavr > /dev/null || exit 1; done
browser-session: asil browser-firmware
	node build/browser/replay.cjs internal/plant/testdata/checks/*.txt
	node browser/operations.mjs
	node --test browser/*.test.mjs
browser-page: browser-firmware
	@$(FIND_CHROME) ASIL_BROWSER_PAGE=$(CURDIR)/build/browser/page go test -count=1 -tags uitest -parallel 4 -run TestBrowser -v ./uitest

# end-to-end scenarios against the real firmware
# -timeout: on a slow CI runner the set takes longer than go test's default of 10 minutes
e2e:
	go test -count=1 -timeout 20m ./e2e/...

# the same in groups, split by E2E_GOLDEN and PART (cmd/e2epart); each writes E2E_REPORT
e2e-golden:
	go run ./cmd/e2epart run --golden '$(E2E_GOLDEN)' --group golden:$(PART) --report $(E2E_REPORT)

e2e-rest:
	go run ./cmd/e2epart run --golden '$(E2E_GOLDEN)' --group rest:$(PART) --report $(E2E_REPORT)

# the AVR hex of TARGET is byte-identical between trunk and the lock commit
check-avr:
	bin/check-avr-identical.sh $(TARGET)
