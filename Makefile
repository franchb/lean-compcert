# lean-compcert: Lean 4 -> lean-go IR -> C99 -> CompCert.
#
#   make setup-compcert  pinned opam switch with CompCert (slow, ~1 h on 2 cores)
#   make check           everything below that needs no regeneration
#   make lean            build the Lean sources and proofs, check their axioms
#   make go-test         emitter unit tests (primitives are compiled with $(CC))
#   make generated-check regenerate the C and tests and require no diff
#   make diff            differential tests: Lean vs CompCert binary,
#                        CompCert reference interpreter, and gcc with UBSan/ASan
#   make ir              regenerate the IR with lean-go (needs lean-go on PATH)
#   make approach-a      try CompCert on Lean's own emitted C

EXAMPLES   := clamp turnstile arith connection
WORK       := work
LCC        := bin/lcc
CCOMP      ?= ccomp
CC         ?= cc
CCOMPFLAGS ?= -O -std=c99
# The reference interpreter runs at most this many vectors per example (strided).
INTERP_LINES ?= 1000000
GCCFLAGS   ?= -std=c99 -pedantic -Wall -Wextra -Werror -O2 -fsanitize=undefined,address -fno-sanitize-recover=all

.PHONY: all check lean go-test generated-check regen diff ir approach-a setup-compcert clean $(EXAMPLES:%=diff-%)

all: check

check: go-test lean generated-check diff

$(LCC): $(shell find cmd internal -name '*.go') go.mod
	go build -o $(LCC) ./cmd/lcc

lean:
	lake build
	lake build Connection ConnectionProofs
	lake env lean scripts/CheckProofs.lean

go-test:
	go vet ./...
	go test ./...

ir:
	for ex in $(EXAMPLES); do scripts/gen-ir.sh $$ex || exit 1; done

generated-check: $(LCC)
	for ex in $(EXAMPLES); do scripts/check-validation.sh $$ex || exit 1; done
	rm -rf $(WORK)/regen
	for ex in $(EXAMPLES); do LCC=$(LCC) scripts/gen-c.sh $$ex $(WORK)/regen || exit 1; \
	  diff -r examples/$$ex/c $(WORK)/regen/$$ex/c && diff -r examples/$$ex/test $(WORK)/regen/$$ex/test || \
	  { echo "generated files of $$ex are stale: run make regen" >&2; exit 1; }; done

regen: $(LCC)
	for ex in $(EXAMPLES); do LCC=$(LCC) scripts/gen-c.sh $$ex || exit 1; done

diff: $(EXAMPLES:%=diff-%)

$(EXAMPLES:%=diff-%): diff-%:
	EX=$* CCOMP="$(CCOMP)" CCOMPFLAGS="$(CCOMPFLAGS)" CC="$(CC)" GCCFLAGS="$(GCCFLAGS)" \
	  INTERP_LINES=$(INTERP_LINES) WORK=$(WORK) scripts/diff-test.sh

approach-a:
	approach-a/run.sh

setup-compcert:
	scripts/setup-compcert.sh

clean:
	rm -rf $(WORK) bin
