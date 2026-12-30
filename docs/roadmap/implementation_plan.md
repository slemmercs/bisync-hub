# Implementation Plan: High-Leverage Module Decomposition

## Proposed Changes

Decompose the largest, multi-responsibility files identified in the architecture review spanning `fix/headless-docker-oauth-and-sync` (PR #236), `fix/remote-wizard-schema-and-reset` (PR #234, `6b32bd1`), and `refactor/alias-create-remote-payload` (PR #235, `5b82b90`).

All extractions are **behavior-preserving structural refactors** ordered strictly from highest leverage to lowest risk/priority. Every phase must keep existing TypeScript contracts (`models.gen.ts`), Vitest suites, `vue-tsc --noEmit`, `vite build`, and Go tests green.

### Affected Components & Packages (Priority Order)

#### Phase 1 — `ConflictReviewModal.vue` (**1,443 LOC**) *(Highest Leverage)*
Single largest file in the repository (~615 lines of review state/filtering/staging logic + ~828 lines of multi-tab template).
- `dashboard/frontend/src/composables/useConflictReviewFilters.ts` *(new)*: Extract `isResyncBaseline`, `filteredConflicts`, `filteredDeletions`, `filteredRawDeletions`, `filteredResyncItems`, `conflictsCount`, `deletionsCount`, `resyncCount`, and `stagedCount`.
- `dashboard/frontend/src/components/review/ConflictItemsTab.vue` *(new)*: Extract conflict resolution list and row actions.
- `dashboard/frontend/src/components/review/DeletionsReviewTab.vue` *(new)*: Extract pending & raw deletions tab.
- `dashboard/frontend/src/components/review/ResyncBaselineTab.vue` *(new)*: Extract resync baseline inspection tab.
- `dashboard/frontend/src/components/ConflictReviewModal.vue` *(modify)*: Retain thin dialog shell (~250 LOC) coordinating tab selection, summary counts, and commit/cancel actions.

#### Phase 2 — `ProfileFormTab.vue` (**769 LOC**)
Combines general form fields, encryption/pipeline introspection, exclude-pattern baseline warnings + resync preview trigger, provider option defaults, and live CLI preview synthesis.
- `dashboard/frontend/src/composables/useProfileCliPreview.ts` *(new)*: Extract `synthesizedCliPreview`, `copyCli()`, and `ensureProviderOptionsDefaults()`.
- `dashboard/frontend/src/components/profiles/ProfileEncryptionBanner.vue` *(new)*: Extract `selectedRemotePipeline`, `isSwitchingEncryption`, and warning banner.
- `dashboard/frontend/src/components/profiles/ProfileCliPreviewPanel.vue` *(new)*: Extract synthesized command preview card and copy button (with unmount timer cleanup).
- `dashboard/frontend/src/components/profiles/ProfileFormTab.vue` *(modify)*: Focus on form sections, validation (`hasMissingRequiredGeneral`), and save emit (~350–400 LOC).

#### Phase 3 — `stores/remotes.ts` (**558 LOC**) *(Touched Across All 3 Branches)*
Currently acts as a catch-all store spanning 6 distinct domains.
- `dashboard/frontend/src/stores/remoteAuth.ts` *(new)*: Extract `reconnectModal`, `reconnectRemote`, `submitRemoteToken`, `cancelReconnect`, `stopOAuth`, `auditModal`, and `viewAuthAudit`.
- `dashboard/frontend/src/stores/remoteWrappers.ts` *(new)*: Extract `hasherModal`, `openHasherManager`, `closeHasherManager`, `wrapHasher`, `executeHasherCommand`, `cryptModal`, `openCryptWrap`, `closeCryptWrap`, and `wrapCrypt`.
- Localize `migrationModal`, `openMigrationWizard`, `closeMigrationWizard`, and `saveMigrationCredentials` into the migration wizard modal/composable.
- `dashboard/frontend/src/stores/remotes.ts` *(modify)*: Retain core inventory, providers, CRUD (`fetchRemotes`, `createRemote`, `deleteRemote`), `validateRemote`, `clearValidationTimers`, and `isHeadless`.
- Update component imports and Vitest mocks referencing the moved actions/state.

#### Phase 4 — `WizardStepConfigure.vue` (**517 LOC**)
Template is 433 lines vs 83 lines of script; inlines auth mode selection, headless token paste, provider capability warnings, sync target preview, and dynamic form rendering.
- `dashboard/frontend/src/components/wizard/WizardAuthModeSection.vue` *(new)*: Extract interactive vs headless token input (`<input type="password" autocomplete="off">`), sanitized `authorizeCommand`, and clipboard copy timer with `onUnmounted` cleanup.
- `dashboard/frontend/src/components/wizard/WizardProviderNoticeBanner.vue` *(new)*: Extract virtual / bisync-incompatible / bucket-based warnings and `resolvedSyncTarget` summary.
- `dashboard/frontend/src/components/wizard/WizardStepConfigure.vue` *(modify)*: Slim down to ~220 LOC orchestration shell.

#### Phase 5 — Tier 2 Frontend Cleanups
- `dashboard/frontend/src/stores/dedupe.ts` (**505 LOC**): Extract pure cache helpers (`get/set/removeDedupeCache`) to `dashboard/frontend/src/utils/dedupeCache.ts` and directory explorer browsing state (`loadExplorer`, `navigateExplorerParent`, `selectExplorerItem`) to a focused composable.
- `dashboard/frontend/src/components/header/HeaderActionToolbar.vue` (**514 LOC**): Extract popover/menu sub-groups (sync actions vs utility triggers) if further controls are added.

#### Phase 6 — Tier 3 Go Backend Watchlist *(Preventive Only — Currently <400 LOC)*
- `internal/core/client/remotes.go` (**397 LOC**): If touched again, split `GetRemoteAuthConfig`, `OAuthStatus`, `OAuthStop`, and `GetProviders` into `internal/core/client/remotes_oauth.go` (~150 LOC).
- `internal/services/sync_actions.go` (**354 LOC**): If direct process supervision expands, split `runBisyncDirect` and `stopActiveDirectSync` into `internal/services/sync_direct.go` (~120 LOC).

### Technical Strategy & Data Flow
- Preserve all external props, emits, and store return signatures at the boundary where possible to minimize churn across callers.
- Keep cross-cutting state in typed Pinia stores (`stores/remotes.ts`, `stores/remoteAuth.ts`, `stores/remoteWrappers.ts`) and feature-local modal/tab state inside local composables or components.
- Execute **one micro-task per commit** on `refactor/decompose-high-leverage-modules` so each extraction is independently reviewable and revertible.

### Safety & Error Handling
- Preserve all existing security boundaries during extraction:
  - Password masking (`<input type="password" autocomplete="off">`) and `onUnmounted` timer cleanup in `WizardAuthModeSection.vue` and `ProfileCliPreviewPanel.vue`.
  - Provider name sanitization (`/^[a-zA-Z0-9_-]+$/`) in `authorizeCommand`.
  - Explicit `confirmed = true` gate before replaying confirmation tokens in `stores/dedupe.ts` and `stores/audit.ts`.
  - Keep `dashboard/frontend/dist/` rebuilt only when committing verified frontend changes.
  - Zero new shadow TypeScript interfaces duplicating `models.gen.ts`.

## Verification Plan
- **Per-phase frontend verification**:
  - `cd dashboard/frontend && npm run test` (all 35+ Vitest suites passing, plus focused new unit tests for newly extracted composables/components such as `WizardAuthModeSection.test.ts`).
  - `cd dashboard/frontend && npm run build` (`vue-tsc --noEmit && vite build`).
- **Go backend verification (if Phase 6 is executed)**:
  - `go test -count=1 -race ./internal/core/client ./internal/services`
  - `go vet ./...`
- **Pre-commit / PR verification**:
  - `./scripts/check.sh loc` and full `./scripts/check.sh` before pushing the PR.
