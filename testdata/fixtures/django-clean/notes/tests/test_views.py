import pytest


@pytest.mark.django_db
def test_anonymous_is_rejected(client):
    assert client.get("/notes/1/").status_code in (401, 403)
