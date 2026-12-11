# Handover: PayUp feedback implementation

## Goal and user decisions

Continue implementing the review feedback for this greenfield Splitwise/Tricount-style app. The user asked for a substantial full-stack implementation, not just a review. Frontend must remain TypeScript/type-safe; use existing shadcn/Base UI patterns. Preserve all pre-existing worktree changes.

Feedback to address:
- Change a group's currency after creation; users may type into the picker, but must select a recognized currency.
- Delete a group (owner-only, with clear confirmation).
- Improve OCR, especially Japanese and Chinese; receipt data should prefill expense items.
- Review the `group_members` redundancy concern; the user asked to implement the review result.
- Redis was raised as a question in the earlier review, not confirmed as a requirement. Do not add Redis without a product requirement.

**Currency behavior is confirmed:** changing currency relabels the group and existing expenses/settlements without changing numeric amounts or applying FX conversion. The UI must warn and ask for confirmation before applying it.

## Work already present in this worktree

The existing branch `feat/core-features` contains broad pre-existing, uncommitted full-stack work: auth, invitations, expense editing and split methods, settlements, OCR drafts, API docs, Air/slog, and migrations. Do not reset, revert, or overwrite unrelated work. `git status --short --branch` was checked at handoff; there are numerous modified and untracked files.

This continuation has also made these partial changes:

- Added [003_group_scoped_members.sql](backend/migrations/003_group_scoped_members.sql) to fold group-scoped role/active membership data into `members`, duplicate/remap reused members per group, update foreign references, and drop `group_members`/`groups.owner_id`.
- Updated [store.go](backend/internal/store/store.go) membership reads/writes for `members.group_id`, `role`, and `active`; added ISO currency normalization, owner-only currency relabeling, group deletion, receipt item persistence, and a shared expense-allocation insert helper.
- Added authenticated owner-only currency and delete handlers in [main.go](backend/cmd/server/main.go); updated [openapi.yaml](backend/openapi.yaml).
- Added searchable `CurrencyPicker` and owner-facing `GroupSettings`; wired creation/settings currency selection and confirmation UI. See [CurrencyPicker.tsx](frontend/src/components/CurrencyPicker.tsx), [GroupSettings.tsx](frontend/src/components/GroupSettings.tsx), [App.tsx](frontend/src/App.tsx), and [GroupPage.tsx](frontend/src/pages/GroupPage.tsx).
- Expanded [ocr.go](backend/internal/receipt/ocr.go) for currency-sensitive minor-unit parsing, Japanese/Chinese Tesseract language selection, and line-based item suggestions; added tests in [ocr_test.go](backend/internal/receipt/ocr_test.go). Draft items are persisted/returned and used to prefill the item split form. Added language selection and API docs.
- The generated shadcn Base UI `combobox`, `input-group`, and `alert-dialog` sources were moved into `frontend/src/components/ui/` because the CLI wrote to the wrong path. They are currently untracked and should be retained.

## Immediate next actions

1. Run `gofmt` on changed Go files, then `cd backend && go test ./...`.
2. Run `cd frontend && npm run build && npm run lint` (use the repo's existing package manager/lockfile convention).
3. Fix compile/type/lint/test failures before extending features. The last successful `go test ./...` occurred **before** the newer owner routes, currency/store changes, and OCR rewrite; it does not validate the current state.
4. Review the migration carefully, then test both a fresh schema and an upgrade from migrations 001/002 on a **disposable** PostgreSQL database. Never apply an unverified migration to the user's local database.
5. Update [Dockerfile](backend/Dockerfile) with the Alpine Tesseract Japanese, Simplified Chinese, and Traditional Chinese trained-data packages, verify exact package names with an image build, and confirm the language combinations work in the container. This is not done yet; the Dockerfile currently has only English Tesseract data.
6. Inspect and repair edge cases in the currency picker, delete route path, and AlertDialog mutation flow. In particular, verify a failed currency/delete request remains visible in its confirmation dialog rather than the action closing the dialog before the request result.
7. Complete the `GroupPage` workflow extraction only if it can be done without widening scope; current page remains large. The redundant allocation insert loops were consolidated, but a full page split is unfinished.
8. Check all remaining `group_members`/`owner_id` references, schema constraints, and deletion cascades after migration. Keep user-owned pre-existing work intact.

## Known cautions

- The membership fold is a deliberate schema change because this app models a member as belonging to one group. Fifty thousand relationship rows are not inherently wasteful in a relational design; document that distinction and verify the migration preserves all references, including members reused across groups.
- `CurrencyPicker` uses `Intl.supportedValuesOf("currency")`; verify the project TypeScript target and runtime support. Server-side ISO 4217 validation remains authoritative.
- Backend OCR currency fraction digits are currently handled by a hand-maintained currency-code switch, while the frontend uses `Intl.NumberFormat`. Check that they agree for supported currencies and avoid promising universal minor-unit correctness without coverage.
- OCR item/total parsing is heuristic. Keep every suggestion reviewable; tests should cover ambiguous/partial totals and Japanese/Chinese examples.
- `003_group_scoped_members.sql` assumes existing members all have a group membership and every group has an owner membership; the migration fails explicitly otherwise. Test duplicate member/account remapping and foreign keys.
- The existing Git branch is `feat/core-features`; the user's earlier request to use `main` applied to initial git setup. Do not rename or change branches as part of this continuation.

## Verification record

- Passed earlier: `cd backend && go test ./...` after the initial membership query refactor.
- Not run after the latest edits: Go formatting/tests, frontend build/lint, migration tests, or Docker build.
- Retrieved modern-web guidance for selection controls, accessible forms, and dialogs; shadcn Base UI patterns are present in the new UI components.
