.PHONY: build deb package-linux dev test lint mutation-go mutation-frontend mock install-hooks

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