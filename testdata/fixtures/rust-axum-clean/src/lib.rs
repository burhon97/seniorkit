//! Notes API: routes, state, and the pieces they are built from.

pub mod auth;
pub mod config;
pub mod error;
pub mod notes;

use std::sync::Arc;
use std::time::Duration;

use axum::extract::DefaultBodyLimit;
use axum::routing::get;
use axum::{Router, middleware};
use sqlx::SqlitePool;
use tower_http::timeout::TimeoutLayer;
use tower_http::trace::TraceLayer;

use crate::auth::JwtKeys;

/// Largest request body any route accepts.
const BODY_LIMIT: usize = 64 * 1024;

/// Shared by every handler; cheap to clone.
#[derive(Clone)]
pub struct AppState {
    pub db: SqlitePool,
    pub keys: Arc<JwtKeys>,
}

/// Builds the router with its middleware. Every route except `/health` needs a valid token.
pub fn app(state: AppState) -> Router {
    let protected = notes::routes().route_layer(middleware::from_fn_with_state(
        state.clone(),
        auth::require_user,
    ));
    Router::new()
        .route("/health", get(|| async { "ok" }))
        .merge(protected)
        .layer(DefaultBodyLimit::max(BODY_LIMIT))
        .layer(TimeoutLayer::with_status_code(
            axum::http::StatusCode::REQUEST_TIMEOUT,
            Duration::from_secs(10),
        ))
        .layer(TraceLayer::new_for_http())
        .with_state(state)
}
