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


def register_and_login():
    user = new_user()
    response = requests.post(f"{BASE_URL}/register", json=user, timeout=REQUEST_TIMEOUT)
    assert response.status_code == 201, response.text

    response = requests.post(f"{BASE_URL}/login", json=user, timeout=REQUEST_TIMEOUT)
    assert response.status_code == 200, response.text
    token = response.json()["token"]
    assert isinstance(token, str) and token
    return {"Authorization": f"Bearer {token}"}


@pytest.fixture(scope="module")
def auth_headers():
    return register_and_login()


def create_task(headers, *, retry_for=0):
    deadline = time.monotonic() + retry_for
    while True:
        response = requests.post(
            f"{BASE_URL}/task",
            headers=headers,
            json={"filter": {"name": "Negative"}, "image": SAMPLE_PNG},
            timeout=REQUEST_TIMEOUT,
        )
        if response.status_code != 503 or time.monotonic() >= deadline:
            break
        time.sleep(0.5)

    assert response.status_code == 201, response.text
    task_id = response.json()["task_id"]
    assert isinstance(task_id, str) and task_id
    return task_id


def wait_for_task_ready(headers, task_id):
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        response = requests.get(
            f"{BASE_URL}/status/{task_id}", headers=headers, timeout=REQUEST_TIMEOUT
        )
        assert response.status_code == 200, response.text
        status = response.json()["status"]
        if status == "ready":
            return
        assert status == "in_progress", response.text
        time.sleep(0.5)
    pytest.fail(f"Task {task_id} did not become ready in time")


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
    wait_for_task_ready(auth_headers, task_id)
    result_url = f"{BASE_URL}/result/{task_id}"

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


def test_task_is_visible_only_to_owner(auth_headers):
    other_headers = register_and_login()
    task_id = create_task(auth_headers)
    wait_for_task_ready(auth_headers, task_id)

    for path in (f"/status/{task_id}", f"/result/{task_id}"):
        owner_response = requests.get(
            f"{BASE_URL}{path}", headers=auth_headers, timeout=REQUEST_TIMEOUT
        )
        assert owner_response.status_code == 200, owner_response.text

        other_response = requests.get(
            f"{BASE_URL}{path}", headers=other_headers, timeout=REQUEST_TIMEOUT
        )
        assert other_response.status_code == 404, other_response.text


@pytest.mark.parametrize(
    ("filter_name", "image"),
    [
        pytest.param("Negative", "not-base64", id="invalid-base64"),
        pytest.param("Negative", "aGVsbG8=", id="not-png"),
        pytest.param("Unsupported", SAMPLE_PNG, id="unknown-filter"),
    ],
)
def test_create_task_rejects_invalid_input(auth_headers, filter_name, image):
    response = requests.post(
        f"{BASE_URL}/task",
        headers=auth_headers,
        json={"filter": {"name": filter_name}, "image": image},
        timeout=REQUEST_TIMEOUT,
    )
    assert response.status_code == 400, response.text
    assert "task_id" not in response.text


@pytest.mark.skipif(
    os.getenv("TEST_RABBITMQ_RECOVERY") != "1",
    reason="This test runs after the workflow restarts RabbitMQ",
)
def test_task_after_rabbitmq_restart(auth_headers):
    task_id = create_task(auth_headers, retry_for=30)
    wait_for_task_ready(auth_headers, task_id)
    response = requests.get(
        f"{BASE_URL}/result/{task_id}", headers=auth_headers, timeout=REQUEST_TIMEOUT
    )
    assert response.status_code == 200, response.text
    assert base64.b64decode(response.json()["result"], validate=True).startswith(
        b"\x89PNG\r\n\x1a\n"
    )


@pytest.mark.skipif(
    not os.getenv("TEST_COMMIT_TOKEN"),
    reason="This test requires the workflow to stop the processor and pass its token",
)
def test_task_failure_report(auth_headers):
    task_id = create_task(auth_headers)
    status_url = f"{BASE_URL}/status/{task_id}"
    before = requests.get(status_url, headers=auth_headers, timeout=REQUEST_TIMEOUT)
    assert before.status_code == 200, before.text
    assert before.json()["status"] == "in_progress", before.text

    reason = "image processing failed in the test"
    response = requests.post(
        f"{BASE_URL}/commit",
        headers={"X-Commit-Token": os.environ["TEST_COMMIT_TOKEN"]},
        json={"task_id": task_id, "error": reason},
        timeout=REQUEST_TIMEOUT,
    )
    assert response.status_code == 204, response.text

    status = requests.get(status_url, headers=auth_headers, timeout=REQUEST_TIMEOUT)
    assert status.status_code == 200, status.text
    assert status.json()["status"] == "failed"
    assert status.json()["error"] == reason

    result = requests.get(
        f"{BASE_URL}/result/{task_id}", headers=auth_headers, timeout=REQUEST_TIMEOUT
    )
    assert result.status_code == 409, result.text
    assert result.text.strip() == reason
