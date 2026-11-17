FROM rust:1.100 AS build
WORKDIR /app
COPY . .
RUN cargo build --release --locked

FROM debian:bookworm-slim
RUN useradd --system --uid 10001 app
COPY --from=build /app/target/release/notes-api /usr/local/bin/notes-api
USER app
ENV BIND_ADDR=0.0.0.0:3000
EXPOSE 3000
CMD ["notes-api"]
