"""Settings read from the environment."""

from pydantic_settings import BaseSettings


class Settings(BaseSettings):
    database_url: str
    jwt_secret: str


settings = Settings()  # type: ignore[call-arg]
