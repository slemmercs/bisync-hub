# ADR-026: Dual-Context Route Scope Model (Fleet, Profile & Remote)

**Status:** Proposed *(tracked in Issue [#142](https://github.com/slemmercs/bisync-hub/issues/142))*

**Date:** 2026-12-31

---

## Context

The Bisync Hub Cockpit combines views that operate on fundamentally different scopes: fleet-wide management (Fleet Overview, Storage Remotes, Audit Ledger, System Settings), single-profile views (Telemetry, profile Explorer), and single-remote views (Storage Remote detail, remote Explorer). Without an explicit, enforced scope model, operators cannot easily tell whether a view or sync button affects one profile or the entire fleet—creating confusion and risk of unintended bulk actions.

---

## Decision

Adopt a strict, route-driven **Dual-Context Scope Model** across the Vue 3 router, header chrome, action buttons, and Audit Ledger filtering:

### 1. Closed Scope Vocabulary (`route.meta.scope`)

Every route declares exactly one `meta.scope`:

| Scope | Meaning | Examples | Header Badge |
| :--- | :--- | :--- | :--- |
| `fleet` | Spans all profiles and remotes | Fleet Overview, System Settings, Audit Ledger, Transfers (`#137`) | `Fleet Scope` |
| `profile` | Operates on one selected profile | Telemetry, profile Explorer | `Profile: <name>` |
| `remote` | Operates on one storage remote | Storage Remote detail, remote Explorer | `Remote: <name>` |

- Transfers (`#137`) are always `fleet` scope (they may involve two remotes and no profile), displaying source and destination remotes as context chips rather than a scope.
- A unit test **must fail** if any registered route omits `meta.scope`.

### 2. Single Source of Truth in `AppHeader.vue`

- `AppHeader.vue` derives the scope badge solely from the active route's `meta.scope` and route parameters.
- Individual views must not render their own competing scope badges.

### 3. URL as Canonical Context

- Profile-scoped routes encode the profile ID in the URL (e.g., `/profiles/:id/telemetry`) so deep links, reloads, and bookmarks restore the exact context.
- Explorer derives `profile` vs. `remote` scope from its entry route (`:id` vs. Storage Remotes).
- Active selection must never be stored solely in `localStorage`.

### 4. Inline Profile Switcher & Lifecycle Safety

- Displayed on `profile` and `remote` scoped views beside the scope badge.
- Searchable (type-ahead), sorted by recent use then name, showing status per entry, and supporting at least 50 profiles.
- Switching with unsaved changes prompts the operator to save, discard, or cancel before navigating.
- Deleting the currently active profile redirects to Fleet Overview with a notice; renaming updates the badge from the profile store without altering the URL (since routes key on ID).

### 5. Target-Explicit Sync Actions

- Action buttons explicitly name their target and count: e.g., **Sync this profile (Photos)** vs. **Sync all profiles (12)**.
- Bulk actions display the number of affected profiles before confirmation.

### 6. Server-Side Audit Ledger Profile Filter

- Default view displays all profiles.
- The filter pill (`All Profiles` or `Filter: <name>`) is hidden when no profile is active and persists in the URL (`?profile=<id>`).
- Filtering is executed **server-side** as a query parameter (never client-side over a single loaded page).
- The filter is a read convenience only: it never alters stored `audit_logs` rows, the SHA-256 hash chain (`prev_hash`/`curr_hash`), or integrity verification fields ([ADR-004](ADR-004-Immutable-Audit-Ledger.md)).

### 7. Accessibility Requirements

- Decorative scope icons carry `aria-hidden`; the scope pill exposes an accessible name (e.g., `"Scope: Fleet"` or `"Scope: Profile Photos"`).
- Scope is communicated with text, never color alone (WCAG 1.4.1), across all supported themes.
- Long names truncate cleanly with a tooltip revealing the full name; mobile header layout defines explicit placement for the switcher.

---

## Rationale

1. **Eliminates Scope Ambiguity**: Deriving badges from `route.meta.scope` and encoding `:id` in URLs guarantees the UI always tells the truth about what a view or button affects.
2. **Test-Enforced Governance**: Failing CI on routes missing `meta.scope` prevents gradual UX drift as new views (e.g., Transfers `#137`) are added.
3. **Preserves Audit Integrity**: Making the profile filter strictly server-side and read-only keeps cryptographic audit verification trustworthy.

---

## Consequences

### Positive
- Predictable deep links, bookmarks, and operator mental model across fleet, profile, and remote views.
- Safer sync triggers with explicit target names and counts.

### Negative / Trade-offs
- Requires URL migration/redirects for any existing profile-scoped views that previously relied only on local state, plus header responsiveness work on narrow viewports.

---

## Related Principles

- [Product Principle 3: Explainability Over Black Boxes](../PRODUCT_PRINCIPLES.md#3-explainability-over-black-boxes)
- [Product Principle 1: Safety Before Automation](../PRODUCT_PRINCIPLES.md#1-safety-before-automation)

---

## Related ADRs

- [ADR-001: Profiles As Primary User Object](ADR-001-Profiles-As-Primary-User-Object.md)
- [ADR-004: Cryptographic Append-Only SQLite Audit Ledger](ADR-004-Immutable-Audit-Ledger.md)
- [ADR-011: Modern Frontend Component Architecture & Pre-Compiled Single Binary Embeddings](ADR-011-Modern-Frontend-Component-Architecture-And-Precompiled-Single-Binary.md)

---

## Metadata

**Owner:** @maintainer

**Tags:** ux, routing, frontend, vue3, scope-model, accessibility, audit-filter
