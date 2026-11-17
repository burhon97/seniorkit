# Notes API

A small notes service: axum, SQLx on SQLite, JWT bearer auth.

```sh
cp .env.example .env   # then set JWT_SECRET
cargo run
cargo test
```

Endpoints (all need `Authorization: Bearer <jwt>` with a `sub` claim):

- `GET /notes` - list your notes
- `POST /notes` - create `{"title": "...", "body": "..."}`
- `GET /notes/{id}` - one of your notes
- `DELETE /notes/{id}` - delete one of your notes
- `GET /health` - liveness, no auth
