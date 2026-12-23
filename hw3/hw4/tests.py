import base64
import os
import re
import struct
import subprocess
import time
import uuid
import zlib

import pytest
import requests


BASE_URL = os.getenv("BASE_URL", "http://127.0.0.1:8000").rstrip("/")
REQUEST_TIMEOUT = 10
MAX_REQUEST_BYTES = 8 << 20
SAMPLE_PNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4z8AAAAMBAQDJ/pLvAAAAAElFTkSuQmCC"


def new_user():
    return {"username": f"user_{uuid.uuid4()}", "password": "password228"}


def wait_until_api_is_ready():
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


@pytest.fixture(scope="module", autouse=True)
def wait_for_api():
    wait_until_api_is_ready()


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


def get_task_status(headers, task_id):
    response = requests.get(
        f"{BASE_URL}/status/{task_id}", headers=headers, timeout=REQUEST_TIMEOUT
    )
    assert response.status_code == 200, response.text
    return response.json()


def wait_for_task_ready(headers, task_id, *, timeout=30):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        status = get_task_status(headers, task_id)
        if status["status"] == "ready":
            return
        assert status["status"] == "in_progress", status
        time.sleep(0.5)
    pytest.fail(f"Task {task_id} did not become ready in {timeout} seconds")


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


def test_create_task_rejects_oversized_body(auth_headers):
    body = (
        '{"filter":{"name":"Negative"},"image":"' + SAMPLE_PNG + '"}'
    ).encode()
    body += b" " * (MAX_REQUEST_BYTES + 1 - len(body))
    response = requests.post(
        f"{BASE_URL}/task",
        headers={**auth_headers, "Content-Type": "application/json"},
        data=body,
        timeout=REQUEST_TIMEOUT,
    )
    assert response.status_code == 413, response.text
    assert "task_id" not in response.text


def grayscale_png(width, height):
    def chunk(name, data):
        return struct.pack(">I", len(data)) + name + data + struct.pack(
            ">I", zlib.crc32(name + data)
        )

    header = struct.pack(">IIBBBBB", width, height, 8, 0, 0, 0, 0)

    rows = bytes((width + 1) * height)
    return (
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", header)
        + chunk(b"IDAT", zlib.compress(rows))
        + chunk(b"IEND", b"")
    )


@pytest.mark.parametrize(
    ("width", "height"),
    [
        pytest.param(4097, 1, id="too-wide"),
        pytest.param(1, 4097, id="too-tall"),
        pytest.param(2049, 2048, id="too-many-pixels"),
    ],
)
def test_create_task_rejects_oversized_image(auth_headers, width, height):
    image = base64.b64encode(grayscale_png(width, height)).decode()
    response = requests.post(
        f"{BASE_URL}/task",
        headers=auth_headers,
        json={"filter": {"name": "Negative"}, "image": image},
        timeout=REQUEST_TIMEOUT,
    )
    assert response.status_code == 413, response.text
    assert "task_id" not in response.text


@pytest.fixture
def recovery_compose():
    if os.getenv("RUN_HW4_RECOVERY") != "1":
        pytest.skip("This test runs against the isolated Compose project in CI")

    project = os.getenv("COMPOSE_PROJECT_NAME", "")
    assert re.fullmatch(r"hw4-ci-[0-9]+-[0-9]+", project), (
        "Recovery tests require a dedicated HW4 CI Compose project"
    )

    def run(*args):
        return subprocess.check_output(
            ["docker", "compose", "-p", project, *args], text=True, timeout=90
        ).strip()

    return run


def app_instances(compose):
    container_ids = [compose("ps", "-q", service) for service in ("api", "processor")]
    assert all(container_ids), "API or processor container is not running"
    return subprocess.check_output(
        ["docker", "inspect", "--format", "{{.Id}} {{.State.StartedAt}}", *container_ids],
        text=True,
        timeout=15,
    ).strip()


def test_rabbitmq_reconnect(auth_headers, recovery_compose):
    compose = recovery_compose
    before = app_instances(compose)
    compose("stop", "rabbitmq")
    compose("start", "--wait", "--wait-timeout", "60", "rabbitmq")

    task_id = create_task(auth_headers)
    wait_for_task_ready(auth_headers, task_id)

    assert app_instances(compose) == before, "API or processor restarted"


def test_outbox_recovers_after_api_restart(auth_headers, recovery_compose):
    compose = recovery_compose
    compose("stop", "rabbitmq")
    try:
        task_id = create_task(auth_headers)
        assert get_task_status(auth_headers, task_id)["status"] == "in_progress"

        compose("restart", "--no-deps", "api")
        wait_until_api_is_ready()
        assert get_task_status(auth_headers, task_id)["status"] == "in_progress"
    finally:
        compose("start", "--wait", "--wait-timeout", "60", "rabbitmq")

    wait_for_task_ready(auth_headers, task_id)


def wait_for_outbox_publication(compose, task_id):
    task_uuid = uuid.UUID(task_id)
    query = (
        "SELECT published_at IS NOT NULL "
        f"FROM task_outbox WHERE task_id = '{task_uuid}'::uuid"
    )
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        result = compose(
            "exec", "-T", "postgres", "psql", "-X", "-U", "app", "-d", "tasks",
            "-v", "ON_ERROR_STOP=1", "-Atc", query
        )
        if result == "t":
            return
        time.sleep(0.5)
    pytest.fail(f"Outbox publication for task {task_id} was not confirmed")


def test_outbox_recovers_purged_message(auth_headers, recovery_compose):
    compose = recovery_compose
    compose("stop", "processor")
    try:
        task_id = create_task(auth_headers)
        wait_for_outbox_publication(compose, task_id)
        assert get_task_status(auth_headers, task_id)["status"] == "in_progress"

        compose("exec", "-T", "rabbitmq", "rabbitmqctl", "purge_queue", "image_tasks")
    finally:
        compose("start", "processor")

    wait_for_task_ready(auth_headers, task_id, timeout=90)


def test_failed_task_status(auth_headers, recovery_compose):
    compose = recovery_compose
    complete_token = os.environ["COMPLETE_TOKEN"]
    compose("stop", "processor")
    try:
        task_id = create_task(auth_headers)
        assert get_task_status(auth_headers, task_id)["status"] == "in_progress"

        reason = "image processing failed in the test"
        response = requests.post(
            f"{BASE_URL}/complete",
            headers={"Complete-Token": complete_token},
            json={"task_id": task_id, "error": reason},
            timeout=REQUEST_TIMEOUT,
        )
        assert response.status_code == 204, response.text
        status = get_task_status(auth_headers, task_id)
        assert status["status"] == "failed"
        assert status["error"] == reason

        result = requests.get(
            f"{BASE_URL}/result/{task_id}", headers=auth_headers, timeout=REQUEST_TIMEOUT
        )
        assert result.status_code == 409, result.text
        assert reason in result.text
    finally:
        compose("start", "processor")
