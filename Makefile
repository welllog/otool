.PHONY: all app windows linux sidecar download-sidecar clean test

all:
	./scripts/build.sh all

app:
	./scripts/build.sh app

windows:
	./scripts/build.sh windows

linux:
	./scripts/build.sh linux

sidecar:
	./scripts/fetch_sidecar.sh --status

download-sidecar:
	./scripts/fetch_sidecar.sh --download

test:
	go test -count=1 -race -v ./...

clean:
	./scripts/build.sh clean
