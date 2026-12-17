# Dependency license policy

Language dependencies declared in `Cargo.toml`, `go.mod`, `package.json`, and `pyproject.toml` use one of:

- MIT
- Apache-2.0
- BSD-2-Clause
- BSD-3-Clause
- ISC
- MPL-2.0

`scripts/license-check.py` rejects `GPL`, `AGPL`, `BUSL-1.1`, and `SSPL` in those manifests.

OpenTofu is MPL-2.0. Valkey is BSD-3-Clause. ClickHouse, the OpenTelemetry Collector, and the Go and Rust skeletons in this repo are Apache-2.0. FastAPI and Pydantic are MIT. Uvicorn is BSD-3-Clause. The Temporal Go SDK is MIT.

Postgres uses the PostgreSQL License, a permissive license. It is a named genesis engine, not a vendored library.

Redpanda and Redpanda Console are Business Source License 1.1. The genesis brief names them as local broker images. Their source is not vendored and no service module links it. Replacing the local broker later means an Apache-2.0 Kafka API image such as `apache/kafka:4.4.0`, decided in a later ADR.

`docker-compose.yml` is outside the language-manifest scan on purpose. Adding a BUSL crate or module still fails `make license-check`.
