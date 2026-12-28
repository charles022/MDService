SHELL := /bin/bash
include integration/images.env

.PHONY: build test integration

build:
	mkdir -p bin
	podman run --rm --network none --userns=keep-id \
		-e GOCACHE=/tmp/go-cache -e XDG_CONFIG_HOME=/tmp/go-config \
		-v "$(CURDIR):/src:ro,z" -v "$(CURDIR)/bin:/out:z" -w /src "$(GO_IMAGE)" \
		go build -trimpath -o /out/ ./cmd/...

test:
	podman run --rm --network none --userns=keep-id \
		-e GOCACHE=/tmp/go-cache -e XDG_CONFIG_HOME=/tmp/go-config \
		-v "$(CURDIR):/src:ro,z" -w /src "$(GO_IMAGE)" go test -race ./...

integration:
	./integration/run

.PHONY: verify-backup verify-gpu

verify-backup:
	./integration/backup

verify-gpu:
	./integration/gpu

.PHONY: doctor

doctor:
	./operations/doctor

.PHONY: commission verify-accounts verify-deployment verify-cloud verify-playback verify

commission:
	./operations/commission

verify-accounts:
	./integration/accounts

verify-deployment:
	./integration/quadlets

verify-cloud:
	./integration/cloud

verify-playback:
	./integration/playback

verify: test verify-cloud verify-accounts verify-playback integration verify-backup verify-deployment
