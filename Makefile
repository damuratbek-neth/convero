.PHONY: up down proto migrate lint test license-check data-plane-check

up:
	docker compose up -d

down:
	docker compose down

proto:
	buf lint contracts
	cd contracts && buf generate

migrate:
	docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U postgres -d convero < db/postgres/migrations/0001_init_schema.sql
	docker compose exec -T clickhouse clickhouse-client --multiquery < db/clickhouse/migrations/0001_analytics_schema.sql
	docker compose exec -T redpanda sh /topics/create-topics.sh

lint:
	buf lint contracts
	cargo clippy --manifest-path services/core-ingest/Cargo.toml --all-targets -- -D warnings
	cd services/core-platform && golangci-lint run
	cd apps/web-app && npx tsc --noEmit
	cd apps/edge-bridge && npx tsc --noEmit
	ruff check services/ai-revenue-engine contracts/validators evals/golden_harness scripts
	cd services/ai-revenue-engine && mypy src

test:
	cargo test --manifest-path services/core-ingest/Cargo.toml
	cd services/core-platform && go test ./...
	python3 contracts/validators/check.py
	python3 evals/golden_harness/gate.py

license-check:
	python3 scripts/license-check.py

data-plane-check:
	scripts/data-plane-check.sh

cell-plane-check:
	scripts/cell-plane-check.sh

cell-offer-check:
	python3 scripts/cell-offer-check.py

demo-up:
	docker compose -f docker-compose.yml -f docker-compose.demo.yml up -d --build

demo-seed:
	docker compose -f docker-compose.yml -f docker-compose.demo.yml run --rm demo-sql
	docker compose -f docker-compose.yml -f docker-compose.demo.yml run --rm demo-ch
	docker compose -f docker-compose.yml -f docker-compose.demo.yml run --rm demo-topics

demo-simulate:
	python3 scripts/demo-simulate.py

demo-down:
	docker compose -f docker-compose.yml -f docker-compose.demo.yml down

demo-logs:
	docker compose -f docker-compose.yml -f docker-compose.demo.yml logs -f --tail=100
