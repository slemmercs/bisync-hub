# Task Plan: Scheduled Periodic Integrity Audit & Webhook Drift Alerts (#223)

## Goal
Add optional per-profile periodic read-only integrity audits (`disabled`, `daily`, `weekly`, `monthly`) with lock-skip protection, 1-per-tick anti-thundering-herd throttling, `LastIntegrityAudit` updates on all completed checks, webhook drift/failure alerts, and dashboard UI controls.

## Tasks

- [x] Task 1: Profile model cadence & state fields
  - **Scope**: `internal/profiles/model.go`, `internal/profiles/model_test.go`
  - **Verification**: `go test -race -count=1 ./internal/profiles/...`

- [x] Task 2: IntegrityService scheduler, `LastIntegrityAudit` persistence & webhook drift/failure alerts
  - **Scope**: `internal/services/integrity_service.go`, `internal/services/integrity_scheduler.go`, `internal/services/integrity_service_test.go`
  - **Verification**: `go test -race -count=1 ./internal/services/... -run TestIntegrityService`

- [x] Task 3: Wire IntegrityService scheduler & sync-busy checker in Container
  - **Scope**: `internal/app/container.go`, `internal/app/container_services.go`, `internal/app/container_test.go`
  - **Verification**: `go test -race -count=1 ./internal/app/...`

- [x] Task 4: Frontend types, ProfileSafetySection & ModalIntegrityVerify UI + dist build
  - **Scope**: `dashboard/frontend/src/types/models.gen.ts`, `dashboard/frontend/src/types/models.ts`, `dashboard/frontend/src/components/profiles/ProfileSafetySection.vue`, `dashboard/frontend/src/components/ModalIntegrityVerify.vue`, `dashboard/frontend/dist/`
  - **Verification**: `cd dashboard/frontend && npm run build`

- [x] Task 5: Full verification suite (`go test -race -count=1 ./...` & `./scripts/check.sh`)
  - **Scope**: Entire repository
  - **Verification**: `go test -race -count=1 ./... && ./scripts/check.sh`

## Status Updates

- 2026-12-31: Initialized plan from approved `implementation_plan.md` on branch `feat/scheduled-integrity-audit`.
