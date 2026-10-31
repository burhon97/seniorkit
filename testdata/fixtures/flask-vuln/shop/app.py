import hashlib
import os
import pickle
import random
import sqlite3
import subprocess
import tempfile

import jwt
import requests
import yaml
from flask import Flask, request
from markupsafe import Markup

app = Flask(__name__)


@app.get("/orders")
def orders():
    db = sqlite3.connect("shop.db")
    rows = db.execute(f"SELECT * FROM orders WHERE customer = '{request.args['c']}'").fetchall()
    return {"orders": rows}


@app.post("/export")
def export():
    subprocess.run("tar czf /tmp/out.tgz " + request.form["dir"], shell=True)
    return "ok"


@app.post("/import")
def import_cart():
    cart = pickle.loads(request.data)
    config = yaml.load(request.files["config"].read())
    return {"cart": cart, "config": config}


@app.get("/calc")
def calc():
    # eval(request.args["old"]) was the first version; kept for reference
    return {"result": eval(request.args["expr"])}


@app.get("/rates")
def rates():
    return requests.get("https://rates.example.com/v1", verify=False, timeout=5).json()


def hash_password(password: str) -> str:
    return hashlib.md5(password.encode()).hexdigest()


def reset_token() -> str:
    token = str(random.randint(100000, 999999))
    return token


def login_token(user_id: int) -> str:
    return jwt.encode({"sub": user_id}, "secret", algorithm="HS256")


@app.get("/hello")
def hello():
    return Markup("<b>Hello " + request.args["name"] + "</b>")


def scratch_file() -> str:
    return tempfile.mktemp(suffix=".csv")


def run_admin_script() -> None:
    os.system("python manage_cache.py")


if __name__ == "__main__":
    app.run(host="0.0.0.0", debug=True)
