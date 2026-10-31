"""Item routes."""

from typing import Annotated

import jwt
from fastapi import APIRouter, Depends, Header, HTTPException
from pydantic import BaseModel
from sqlalchemy.orm import Session

from app.config import settings
from app.db import get_session
from app.services.items import NotFoundError, get_item

router = APIRouter(prefix="/items")


class Item(BaseModel):
    id: int
    name: str


def current_user(authorization: Annotated[str, Header()]) -> int:
    try:
        claims = jwt.decode(authorization.removeprefix("Bearer "), settings.jwt_secret, algorithms=["HS256"])
    except jwt.InvalidTokenError as exc:
        raise HTTPException(status_code=401, detail="unauthorized") from exc
    return int(claims["sub"])


@router.get("/{item_id}", response_model=Item)
def read_item(
    item_id: int,
    user: Annotated[int, Depends(current_user)],
    session: Annotated[Session, Depends(get_session)],
) -> dict[str, object]:
    try:
        return get_item(session, user, item_id)
    except NotFoundError as exc:
        raise HTTPException(status_code=404, detail="not found") from exc
