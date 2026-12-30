# Task Plan: High-Leverage Module Decomposition

## Goal
Decompose the largest, multi-responsibility files identified in the architecture review (starting with `ConflictReviewModal.vue` at 1,443 LOC) with behavior-preserving extractions.

## Tasks

- [x] Task 1: Extract `useConflictReviewFilters.ts` composable from `ConflictReviewModal.vue`
  - **Scope**: `dashboard/frontend/src/composables/useConflictReviewFilters.ts`, `dashboard/frontend/src/components/ConflictReviewModal.vue`
  - **Verification**: `cd dashboard/frontend && npm run test -- ConflictReviewModal && npm run build`

- [x] Task 2: Extract `ConflictItemsTab.vue` from `ConflictReviewModal.vue`
  - **Scope**: `dashboard/frontend/src/components/review/ConflictItemsTab.vue`, `dashboard/frontend/src/components/ConflictReviewModal.vue`
  - **Verification**: `cd dashboard/frontend && npm run test -- ConflictReviewModal && npm run build`

- [x] Task 3: Extract `DeletionsReviewTab.vue` and `ResyncBaselineTab.vue` from `ConflictReviewModal.vue`
  - **Scope**: `dashboard/frontend/src/components/review/DeletionsReviewTab.vue`, `dashboard/frontend/src/components/review/ResyncBaselineTab.vue`, `dashboard/frontend/src/components/ConflictReviewModal.vue`
  - **Verification**: `cd dashboard/frontend && npm run test -- ConflictReviewModal && npm run build`

- [x] Task 4: Decompose `ProfileFormTab.vue` (769 LOC)
  - **Scope**: `useProfileCliPreview.ts`, `ProfileEncryptionBanner.vue`, `ProfileCliPreviewPanel.vue`, `ProfileFormTab.vue`
  - **Verification**: `cd dashboard/frontend && npm run test -- ProfileFormTab && npm run build`

- [x] Task 5: Decompose `stores/remotes.ts` (558 LOC)
  - **Scope**: `stores/remoteAuth.ts`, `stores/remoteWrappers.ts`, `stores/remotes.ts`, updated callers/tests
  - **Verification**: `cd dashboard/frontend && npm run test && npm run build`

- [x] Task 6: Decompose `WizardStepConfigure.vue` (517 LOC)
  - **Scope**: `WizardAuthModeSection.vue`, `WizardProviderNoticeBanner.vue`, `WizardStepConfigure.vue`
  - **Verification**: `cd dashboard/frontend && npm run test && npm run build`

- [x] Task 7: Tier 2 Frontend cleanups (`stores/dedupe.ts` cache/explorer helpers)
  - **Scope**: `dashboard/frontend/src/utils/dedupeCache.ts`, `dashboard/frontend/src/stores/dedupe.ts`
  - **Verification**: `cd dashboard/frontend && npm run test && npm run build`

## Status Updates

- 2026-12-30: Initialized task plan from `docs/roadmap/implementation_plan.md`.
- 2026-12-30: Completed Task 1 (`useConflictReviewFilters.ts` extraction; 15/15 `ConflictReviewModal` tests + build passed).
- 2026-12-30: Completed Task 2 (`ConflictItemsTab.vue` extraction; 15/15 `ConflictReviewModal` tests + build passed).
- 2026-12-30: Completed Task 3 (`DeletionsReviewTab.vue` + `ResyncBaselineTab.vue` extraction; `ConflictReviewModal.vue` down to 833 LOC; 15/15 tests + build passed).
- 2026-12-30: Completed Task 4 (`useProfileCliPreview.ts`, `ProfileEncryptionBanner.vue`, `ProfileCliPreviewPanel.vue` extracted from `ProfileFormTab.vue`; test + build passed).
- 2026-12-30: Completed Task 5 (`stores/remoteAuth.ts` + `stores/remoteWrappers.ts` extracted; `stores/remotes.ts` down to 319 LOC with full API compatibility; 35/35 test files, 192/192 tests + build passed).
- 2026-12-30: Completed Task 6 (`WizardAuthModeSection.vue` + `WizardProviderNoticeBanner.vue` extracted; `WizardStepConfigure.vue` down to 337 LOC; 35/35 test files, 192/192 tests + build passed).
- 2026-12-30: Completed Task 7 (`utils/dedupeCache.ts` + `composables/useDedupeExplorer.ts` extracted from `stores/dedupe.ts`; 35/35 test files, 192/192 tests + build passed).
