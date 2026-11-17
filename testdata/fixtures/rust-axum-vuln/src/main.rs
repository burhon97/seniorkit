mod auth;
mod handlers;
mod legacy;

use axum::extract::DefaultBodyLimit;
use axum::routing::{get, post};
use axum::Router;
use tower_http::cors::CorsLayer;

static mut REQUESTS: u64 = 0;

#[tokio::main]
async fn main() {
    let pool = sqlx::PgPool::connect("postgres://shop@localhost/shop").await.unwrap();
    let app = Router::new()
        .route("/products", get(handlers::search))
        .route("/upload", post(handlers::upload))
        .route("/login", post(handlers::login))
        .route("/products/:id", get(handlers::show))
        .layer(CorsLayer::permissive())
        .layer(DefaultBodyLimit::disable())
        .with_state(pool);
    let listener = tokio::net::TcpListener::bind("0.0.0.0:8080").await.unwrap();
    axum::serve(listener, app).await.unwrap();
}
