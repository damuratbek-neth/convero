FROM rust:1.100.1
WORKDIR /src
COPY Cargo.toml Cargo.lock ./
COPY src ./src
COPY config ./config
RUN cargo build --release
EXPOSE 8081
ENTRYPOINT ["/src/target/release/core-ingest"]
