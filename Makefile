.PHONY: install dev build test lint format check docker-up docker-down stack-up stack-down stack-preflight smoke structure contracts-generate contracts-check db-generate db-check db-migrate db-status db-rollback db-seed db-test

install:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/mv.ps1 install

dev:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/mv.ps1 dev

build:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/mv.ps1 build

test:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/mv.ps1 test

lint:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/mv.ps1 lint

format:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/mv.ps1 format

check:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/mv.ps1 check

docker-up:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/mv.ps1 docker-up

docker-down:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/mv.ps1 docker-down

stack-up:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/mv.ps1 stack-up

stack-down:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/mv.ps1 stack-down

stack-preflight:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/mv.ps1 stack-preflight

smoke:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/mv.ps1 smoke

structure:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/mv.ps1 structure

contracts-generate:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/contracts.ps1 generate

contracts-check:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/contracts.ps1 check

db-generate:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/database.ps1 generate

db-check:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/database.ps1 check

db-migrate:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/database.ps1 migrate-up

db-status:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/database.ps1 migrate-status

db-rollback:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/database.ps1 migrate-down

db-seed:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/database.ps1 seed

db-test:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/database.ps1 test
