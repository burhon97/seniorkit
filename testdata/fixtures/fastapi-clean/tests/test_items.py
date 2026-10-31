from fastapi.testclient import TestClient

from app.main import app


def test_requires_auth() -> None:
    client = TestClient(app)
    assert client.get("/items/1").status_code == 422
