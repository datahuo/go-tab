DB ?= data/go_tab.db
BACKUP ?= data/go_tab.db.bak
ADDR ?= 127.0.0.1:8080
FRONTEND ?= frontend/dist
PNPM ?= pnpm
PARITY_BIN ?= /tmp/go-tab-parity

.PHONY: build test parity-test parity-build migrate-dry-run migrate migrate-pro-dry-run migrate-pro migrate-content-dry-run migrate-content migrate-content-pro backup restore upgrade bootstrap-admin reset-admin-password serve serve-pro release verify-release

build:
	$(PNPM) --dir frontend install --frozen-lockfile
	$(PNPM) --dir frontend run build

test:
	go test ./...
	go vet ./...
	$(PNPM) --dir frontend run check
	$(PNPM) --dir frontend run check:engines
	$(PNPM) --dir frontend run check:shell
	$(PNPM) --dir frontend run check:boards

parity-test:
	go test ./backend/parity ./backend/cmd/parity -count=1
	go test -race ./backend/parity -count=1

parity-build:
	go build -o $(PARITY_BIN) ./backend/cmd/parity

migrate-dry-run:
	go run ./backend/cmd/server migrate -db $(DB) -dry-run

migrate:
	go run ./backend/cmd/server migrate -db $(DB)

migrate-pro-dry-run:
	@test -n "$$GO_TAB_PRO_ENTITLEMENT" || (echo '必须设置 GO_TAB_PRO_ENTITLEMENT' >&2; exit 1)
	go run ./backend/cmd/server migrate-pro -db $(DB) -dry-run

migrate-pro:
	@test -n "$$GO_TAB_PRO_ENTITLEMENT" || (echo '必须设置 GO_TAB_PRO_ENTITLEMENT' >&2; exit 1)
	go run ./backend/cmd/server migrate-pro -db $(DB)

migrate-content-dry-run:
	go run ./backend/cmd/server migrate-content -db $(DB) -dry-run

migrate-content:
	go run ./backend/cmd/server migrate-content -db $(DB)

migrate-content-pro:
	@test -n "$$GO_TAB_PRO_ENTITLEMENT" || (echo '必须设置 GO_TAB_PRO_ENTITLEMENT' >&2; exit 1)
	go run ./backend/cmd/server migrate-content -db $(DB) -pro

backup:
	go run ./backend/cmd/server backup -db $(DB) -output $(BACKUP)

restore:
	go run ./backend/cmd/server restore -db $(DB) -input $(BACKUP)

upgrade:
	go run ./backend/cmd/server upgrade -db $(DB) -backup $(BACKUP)

bootstrap-admin:
	@test -n "$$GO_TAB_ADMIN_PASSWORD" || (echo '必须设置 GO_TAB_ADMIN_PASSWORD' >&2; exit 1)
	go run ./backend/cmd/server bootstrap-admin -db $(DB)

reset-admin-password:
	@test -n "$$GO_TAB_ADMIN_PASSWORD" || (echo '必须设置 GO_TAB_ADMIN_PASSWORD' >&2; exit 1)
	go run ./backend/cmd/server reset-admin-password -db $(DB)

serve-pro:
	@test -n "$$GO_TAB_PRO_ENTITLEMENT" || (echo '必须设置 GO_TAB_PRO_ENTITLEMENT' >&2; exit 1)
	go run ./backend/cmd/server serve -db $(DB) -frontend $(FRONTEND) -addr $(ADDR) -pro

serve:
	go run ./backend/cmd/server serve -db $(DB) -frontend $(FRONTEND) -addr $(ADDR)

release:
	./scripts/release.sh

verify-release:
	./scripts/verify-release.sh
