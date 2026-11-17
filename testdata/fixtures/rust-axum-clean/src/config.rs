//! Configuration read once from the environment at startup.

use std::env;

/// Settings the service needs to start.
#[derive(Clone)]
pub struct Config {
    pub database_url: String,
    pub bind_addr: String,
    jwt_secret: String,
}

/// A required setting is missing or invalid.
#[derive(Debug, thiserror::Error)]
pub enum ConfigError {
    #[error("{0} is not set")]
    Missing(&'static str),
    #[error("JWT_SECRET must be at least 32 bytes")]
    WeakSecret,
}

impl Config {
    /// Reads `DATABASE_URL`, `JWT_SECRET`, and `BIND_ADDR` (default `127.0.0.1:3000`).
    pub fn from_env() -> Result<Self, ConfigError> {
        let database_url =
            env::var("DATABASE_URL").map_err(|_| ConfigError::Missing("DATABASE_URL"))?;
        let jwt_secret = env::var("JWT_SECRET").map_err(|_| ConfigError::Missing("JWT_SECRET"))?;
        if jwt_secret.len() < 32 {
            return Err(ConfigError::WeakSecret);
        }
        let bind_addr = env::var("BIND_ADDR").unwrap_or_else(|_| "127.0.0.1:3000".to_owned());
        Ok(Self {
            database_url,
            bind_addr,
            jwt_secret,
        })
    }

    /// The HMAC key for tokens.
    pub fn jwt_secret(&self) -> &[u8] {
        self.jwt_secret.as_bytes()
    }
}
