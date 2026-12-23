.PHONY: run test mac linux windows

run: ## build the interface and start the app
	cd frontend && npm install --no-fund --no-audit && npm run build
	go run -tags production .

test:
	cd frontend && npm install --no-fund --no-audit && npm run build
	go vet ./...
	go test ./...

mac: ## dist/OpsLocker.app
	./scripts/package-mac.sh

linux: ## dist/opslocker_*.deb
	./scripts/package-linux.sh

windows: ## dist/OpsLocker-*-windows.exe
	./scripts/package-windows.sh
