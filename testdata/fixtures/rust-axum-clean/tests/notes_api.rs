//! Calls the real router with an in-memory database.

use std::sync::Arc;

use axum::Router;
use axum::body::Body;
use axum::http::{Request, StatusCode, header};
use http_body_util::BodyExt;
use notes_api::auth::JwtKeys;
use notes_api::{AppState, app};
use serde_json::{Value, json};
use sqlx::sqlite::SqlitePoolOptions;
use tower::ServiceExt;

const SECRET: &[u8] = b"test-secret-that-is-at-least-32-bytes-long";
const FAR_FUTURE: u64 = 4_102_444_800;

async fn setup() -> (Router, Arc<JwtKeys>) {
    let db = SqlitePoolOptions::new()
        .max_connections(1)
        .connect("sqlite::memory:")
        .await
        .expect("in-memory database");
    sqlx::migrate!().run(&db).await.expect("migrations");
    let keys = Arc::new(JwtKeys::new(SECRET));
    (
        app(AppState {
            db,
            keys: keys.clone(),
        }),
        keys,
    )
}

fn token(keys: &JwtKeys, user: &str) -> String {
    format!("Bearer {}", keys.issue(user, FAR_FUTURE).expect("token"))
}

async fn send(
    app: &Router,
    method: &str,
    uri: &str,
    auth: Option<&str>,
    body: Option<Value>,
) -> (StatusCode, Value) {
    let mut req = Request::builder().method(method).uri(uri);
    if let Some(auth) = auth {
        req = req.header(header::AUTHORIZATION, auth);
    }
    let body = match body {
        Some(json) => {
            req = req.header(header::CONTENT_TYPE, "application/json");
            Body::from(json.to_string())
        }
        None => Body::empty(),
    };
    let res = app
        .clone()
        .oneshot(req.body(body).expect("request"))
        .await
        .expect("response");
    let status = res.status();
    let bytes = res.into_body().collect().await.expect("body").to_bytes();
    (
        status,
        serde_json::from_slice(&bytes).unwrap_or(Value::Null),
    )
}

#[tokio::test]
async fn creates_and_reads_own_note() {
    let (app, keys) = setup().await;
    let alice = token(&keys, "alice");
    let (status, created) = send(
        &app,
        "POST",
        "/notes",
        Some(&alice),
        Some(json!({ "title": " Groceries ", "body": "milk" })),
    )
    .await;
    assert_eq!(status, StatusCode::CREATED);
    assert_eq!(created["title"], "Groceries");

    let uri = format!("/notes/{}", created["id"]);
    let (status, fetched) = send(&app, "GET", &uri, Some(&alice), None).await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(fetched["body"], "milk");
}

#[tokio::test]
async fn hides_other_users_notes() {
    let (app, keys) = setup().await;
    let (_, created) = send(
        &app,
        "POST",
        "/notes",
        Some(&token(&keys, "alice")),
        Some(json!({ "title": "a", "body": "" })),
    )
    .await;
    let uri = format!("/notes/{}", created["id"]);
    let bob = token(&keys, "bob");
    assert_eq!(
        send(&app, "GET", &uri, Some(&bob), None).await.0,
        StatusCode::NOT_FOUND
    );
    assert_eq!(
        send(&app, "DELETE", &uri, Some(&bob), None).await.0,
        StatusCode::NOT_FOUND
    );
}

#[tokio::test]
async fn rejects_missing_and_forged_tokens() {
    let (app, _) = setup().await;
    assert_eq!(
        send(&app, "GET", "/notes", None, None).await.0,
        StatusCode::UNAUTHORIZED
    );
    let forged = JwtKeys::new(b"another-secret-that-is-also-32-bytes-long!");
    assert_eq!(
        send(&app, "GET", "/notes", Some(&token(&forged, "alice")), None)
            .await
            .0,
        StatusCode::UNAUTHORIZED
    );
}

#[tokio::test]
async fn validates_input() {
    let (app, keys) = setup().await;
    let alice = token(&keys, "alice");
    let (status, body) = send(
        &app,
        "POST",
        "/notes",
        Some(&alice),
        Some(json!({ "title": "  ", "body": "" })),
    )
    .await;
    assert_eq!(status, StatusCode::UNPROCESSABLE_ENTITY);
    assert_eq!(body["field"], "title");
    let extra = json!({ "title": "a", "body": "", "owner": "bob" });
    assert_eq!(
        send(&app, "POST", "/notes", Some(&alice), Some(extra))
            .await
            .0,
        StatusCode::UNPROCESSABLE_ENTITY
    );
}

#[tokio::test]
async fn health_needs_no_token() {
    let (app, _) = setup().await;
    let res = app
        .oneshot(
            Request::get("/health")
                .body(Body::empty())
                .expect("request"),
        )
        .await
        .expect("response");
    assert_eq!(res.status(), StatusCode::OK);
}
