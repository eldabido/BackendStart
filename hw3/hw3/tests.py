import base64
import os
import time
import uuid

import pytest
import requests


BASE_URL = os.getenv("BASE_URL", "http://127.0.0.1:8000").rstrip("/")
REQUEST_TIMEOUT = 10
SAMPLE_PNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4z8AAAAMBAQDJ/pLvAAAAAElFTkSuQmCC"


def new_user():
    return {"username": f"user_{uuid.uuid4()}", "password": "password228"}


@pytest.fixture(scope="module", autouse=True)
def wait_for_api():
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        try:
            response = requests.get(f"{BASE_URL}/status/probe", timeout=1)
            if response.status_code == 401:
                return
        except (requests.ConnectionError, requests.Timeout):
            pass
        time.sleep(0.5)
    pytest.fail("The API did not become ready")


@pytest.fixture(scope="module")
def auth_headers():
    user = new_user()
    response = requests.post(f"{BASE_URL}/register", json=user, timeout=REQUEST_TIMEOUT)
    assert response.status_code == 201, response.text

    response = requests.post(f"{BASE_URL}/login", json=user, timeout=REQUEST_TIMEOUT)
    assert response.status_code == 200, response.text
    token = response.json()["token"]
    assert isinstance(token, str) and token
    return {"Authorization": f"Bearer {token}"}


def create_task(headers):
    response = requests.post(
        f"{BASE_URL}/task",
        headers=headers,
        json={"filter": {"name": "Negative"}, "image": SAMPLE_PNG},
        timeout=REQUEST_TIMEOUT,
    )
    assert response.status_code == 201, response.text
    task_id = response.json()["task_id"]
    assert isinstance(task_id, str) and task_id
    return task_id


def test_register_user():
    response = requests.post(
        f"{BASE_URL}/register", json=new_user(), timeout=REQUEST_TIMEOUT
    )
    assert response.status_code == 201, response.text


def test_login_user(auth_headers):
    assert auth_headers["Authorization"].startswith("Bearer ")


def test_create_task(auth_headers):
    create_task(auth_headers)


def test_task_status_and_result(auth_headers):
    task_id = create_task(auth_headers)
    status_url = f"{BASE_URL}/status/{task_id}"
    result_url = f"{BASE_URL}/result/{task_id}"

    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        response = requests.get(status_url, headers=auth_headers, timeout=REQUEST_TIMEOUT)
        assert response.status_code == 200, response.text
        status = response.json()["status"]
        if status == "ready":
            break
        assert status == "in_progress", status
        time.sleep(0.5)
    else:
        pytest.fail("The image task did not finish in time")

    response = requests.get(result_url, headers=auth_headers, timeout=REQUEST_TIMEOUT)
    assert response.status_code == 200, response.text
    result = base64.b64decode(response.json()["result"], validate=True)
    assert result.startswith(b"\x89PNG\r\n\x1a\n")
    assert result != base64.b64decode(SAMPLE_PNG, validate=True)

    response = requests.get(
        result_url,
        params={"format": "png"},
        headers=auth_headers,
        timeout=REQUEST_TIMEOUT,
    )
    assert response.status_code == 200, response.content
    assert response.headers["Content-Type"].split(";")[0] == "image/png"
    assert response.content == result


def test_task_not_found(auth_headers):
    task_id = uuid.uuid4()
    for path in (f"/status/{task_id}", f"/result/{task_id}"):
        response = requests.get(f"{BASE_URL}{path}", headers=auth_headers, timeout=REQUEST_TIMEOUT)
        assert response.status_code == 404, response.text


def test_unauthorized_access():
    task_id = uuid.uuid4()
    for method, path in (
        ("POST", "/task"),
        ("GET", f"/status/{task_id}"),
        ("GET", f"/result/{task_id}"),
    ):
        response = requests.request(method, f"{BASE_URL}{path}", timeout=REQUEST_TIMEOUT)
        assert response.status_code == 401, response.text
