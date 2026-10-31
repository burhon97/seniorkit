"""Item business logic."""

from sqlalchemy import text
from sqlalchemy.orm import Session


class NotFoundError(Exception):
    pass


def get_item(session: Session, owner_id: int, item_id: int) -> dict[str, object]:
    row = session.execute(
        text("SELECT id, name FROM items WHERE id = :id AND owner_id = :owner"),
        {"id": item_id, "owner": owner_id},
    ).first()
    if row is None:
        raise NotFoundError
    return {"id": row.id, "name": row.name}
