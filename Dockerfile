FROM rust:1-bookworm AS build
WORKDIR /src
RUN rustup target add wasm32-unknown-unknown \
    && cargo install wasm-bindgen-cli --version 0.2.129 --locked
COPY Cargo.toml Cargo.lock ./
COPY crates/ crates/
COPY src/ src/
COPY fonts/pp-neue-corp/PPNeueCorp-NormalMedium.woff2 fonts/pp-neue-corp/
COPY scripts/web scripts/wasm-env scripts/
COPY web/ web/
RUN cargo build --locked --release -p iridium-server && scripts/web

FROM debian:bookworm-slim
WORKDIR /srv
COPY --from=build /src/target/release/iridium-server /usr/local/bin/iridium-server
COPY --from=build /src/dist dist
ENV MAIL_ADDR=0.0.0.0:8080 MAIL_DB=/data/iridium.db
RUN mkdir -p /data
EXPOSE 8080
CMD ["iridium-server"]
