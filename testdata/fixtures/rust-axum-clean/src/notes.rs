//! Notes: request and response types, handlers, and queries.

use axum::extract::{Path, State};
use axum::http::StatusCode;
use axum::routing::get;
use axum::{Extension, Json, Router};
use serde::{Deserialize, Serialize};
use sqlx::SqlitePool;

use crate::AppState;
use crate::auth::User;
use crate::error::AppError;

const MAX_TITLE: usize = 200;
const MAX_BODY: usize = 10_000;

#[derive(Debug, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct NewNote {
    pub title: String,
    pub body: String,
}

#[derive(Debug, Serialize, sqlx::FromRow)]
pub struct Note {
    pub id: i64,
    pub title: String,
    pub body: String,
    pub created_at: String,
}

pub fn routes() -> Router<AppState> {
    Router::new()
        .route("/notes", get(list).post(create))
        .route("/notes/{id}", get(show).delete(remove))
}

impl NewNote {
    fn validate(&self) -> Result<(), AppError> {
        let title = self.title.trim();
        if title.is_empty() || title.chars().count() > MAX_TITLE {
            return Err(AppError::Validation {
                field: "title",
                message: "1 to 200 characters",
            });
        }
        if self.body.chars().count() > MAX_BODY {
            return Err(AppError::Validation {
                field: "body",
                message: "at most 10000 characters",
            });
        }
        Ok(())
    }
}

async fn list(
    State(state): State<AppState>,
    Extension(user): Extension<User>,
) -> Result<Json<Vec<Note>>, AppError> {
    Ok(Json(list_for(&state.db, &user.0).await?))
}

async fn create(
    State(state): State<AppState>,
    Extension(user): Extension<User>,
    Json(input): Json<NewNote>,
) -> Result<(StatusCode, Json<Note>), AppError> {
    input.validate()?;
    let note = insert(&state.db, &user.0, input.title.trim(), &input.body).await?;
    Ok((StatusCode::CREATED, Json(note)))
}

async fn show(
    State(state): State<AppState>,
    Extension(user): Extension<User>,
    Path(id): Path<i64>,
) -> Result<Json<Note>, AppError> {
    find(&state.db, &user.0, id)
        .await?
        .map(Json)
        .ok_or(AppError::NotFound)
}

async fn remove(
    State(state): State<AppState>,
    Extension(user): Extension<User>,
    Path(id): Path<i64>,
) -> Result<StatusCode, AppError> {
    let done = sqlx::query("DELETE FROM notes WHERE id = ? AND owner = ?")
        .bind(id)
        .bind(&user.0)
        .execute(&state.db)
        .await?;
    if done.rows_affected() == 0 {
        return Err(AppError::NotFound);
    }
    Ok(StatusCode::NO_CONTENT)
}

async fn list_for(db: &SqlitePool, owner: &str) -> Result<Vec<Note>, sqlx::Error> {
    sqlx::query_as::<_, Note>(
        "SELECT id, title, body, created_at FROM notes WHERE owner = ? ORDER BY id DESC LIMIT 100",
    )
    .bind(owner)
    .fetch_all(db)
    .await
}

async fn find(db: &SqlitePool, owner: &str, id: i64) -> Result<Option<Note>, sqlx::Error> {
    sqlx::query_as::<_, Note>(
        "SELECT id, title, body, created_at FROM notes WHERE id = ? AND owner = ?",
    )
    .bind(id)
    .bind(owner)
    .fetch_optional(db)
    .await
}

async fn insert(
    db: &SqlitePool,
    owner: &str,
    title: &str,
    body: &str,
) -> Result<Note, sqlx::Error> {
    sqlx::query_as::<_, Note>(
        "INSERT INTO notes (owner, title, body) VALUES (?, ?, ?) RETURNING id, title, body, created_at",
    )
    .bind(owner)
    .bind(title)
    .bind(body)
    .fetch_one(db)
    .await
}
