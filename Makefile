.PHONY: build deb package-linux install-app uninstall-app dev test lint mutation-go mutation-frontend mock install-hooks

build:
	wails build -tags webkit2_41

NFPM_VERSION := v2.49.2

# Packages the binary already in build/bin/ as a .deb (the release workflow
# builds it first). VERSION defaults to 0.0.0-dev for local packages.
deb:
	VERSION=$${VERSION:-0.0.0-dev} go run github.com/goreleaser/nfpm/v2/cmd/nfpm@$(NFPM_VERSION) \
		pkg --config build/linux/nfpm.yaml --packager deb --target build/bin/

package-linux: build
	$(MAKE) deb

LOCAL_VERSION := 0.0.0-dev
LOCAL_DEB := athena_0.0.0~dev_amd64.deb

# Builds the current code and installs it with apt, replacing whatever athena
# version is installed: --allow-downgrades because 0.0.0~dev sorts below any
# release, --reinstall so a second run with the same version still updates.
# The .deb is copied to a private temp dir because apt's _apt user cannot read
# $HOME; mode 755 lets _apt read it, and a fresh dir avoids a predictable /tmp path.
install-app: build
	VERSION=$(LOCAL_VERSION) $(MAKE) deb
	dir=$$(mktemp -d) && chmod 755 "$$dir" && \
	cp build/bin/$(LOCAL_DEB) "$$dir/$(LOCAL_DEB)" && \
	sudo apt install -y --reinstall --allow-downgrades "$$dir/$(LOCAL_DEB)"; \
	status=$$?; rm -rf "$$dir"; exit $$status

# Removes the athena package. Your data in ~/.athena stays: the package has
# no maintainer scripts, so even purge only deletes the files it installed.
uninstall-app:
	sudo apt purge -y athena

dev:
	wails dev -tags webkit2_41

test:
	go test ./...

lint:
	golangci-lint run

mutation-go:
	@for dir in internal/domain internal/application internal/infrastructure/vectorstore; do \
		if find "$$dir" -name '*.go' ! -name '*_test.go' | grep -q .; then \
			go run github.com/go-gremlins/gremlins/cmd/gremlins@v0.6.0 unleash ./$$dir || exit 1; \
		else \
			echo "No code yet in $$dir — skipping mutation testing."; \
		fi; \
	done

mutation-frontend:
	cd frontend && npm run mutation

mock:
	go run github.com/vektra/mockery/v2@v2.53.6

install-hooks:
	git config core.hooksPath .githooks && chmod +x .githooks/pre-commit .githooks/commit-msg