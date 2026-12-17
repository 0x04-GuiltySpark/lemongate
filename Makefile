.PHONY: fmt lint test docs check integration

fmt:
	gofmt -w $$(git ls-files '*.go')

lint:
	python3 scripts/check-source.py
	go vet ./...

test:
	bash scripts/check-version.sh
	go test -race ./...
	bash scripts/test-install.sh
	node scripts/test-console.mjs
	node scripts/test-connection.mjs
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/test-client-setup.py
	python3 scripts/test-release.py

docs:
	DOCUSAURUS_TELEMETRY_DISABLED=true npm --prefix website run build

check: lint test docs

integration:
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/integration.py
