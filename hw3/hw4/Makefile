.PHONY: up test logs down

GO_VERSION ?= $(shell awk '/^go / { print $$2; exit }' go.mod)
export GO_VERSION

ifndef COMPLETE_TOKEN
COMPLETE_TOKEN := $(shell python3 -c 'import secrets; print(secrets.token_hex(32))')
endif
export COMPLETE_TOKEN

up:
	docker compose up --build --wait --wait-timeout 90

test: up
	docker compose --profile test run --rm --no-deps tests

logs:
	docker compose logs --no-color rabbitmq api processor

down:
	docker compose down
