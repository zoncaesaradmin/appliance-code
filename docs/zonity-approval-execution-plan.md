# Shared approval implementation and qualification plan

**Decision** Adopt DBOS Transact Go v1.11.0 as the single embedded durable execution runtime. Continue to use the existing `sdk/golang/approval` package as the domain-neutral approval and persistence contract. The PostgreSQL-backed request is the durable record of a human decision. DBOS executes short asynchronous reconciliation workflows from committed domain events. Pending human requests consume no DBOS worker.

The preceding [library review](zonity-approval-workflow-library-review.md) compares River, DBOS, GFlow and other candidates. A local qualification with the existing pgx-backed `database/sql` transaction verified that DBOS enqueue participates in the caller's transaction, rolled-back submissions create no job, and committed work is recovered by a new runtime. The repository tests now reproduce the restart qualification, and the compound onboarding integration test runs the actual Identity DBOS callback until every committed event is processed. The open-source DBOS core is MIT-licensed. Its suspend-mode human waiting, auto-upgrade and Conductor integrations involve additional enterprise functionality; this design requires none of those features. River and other engines are unnecessary for the selected execution model. [DBOS source and license](https://github.com/dbos-inc/dbos-transact-golang/tree/v1.11.0), [transactional enqueue](https://docs.dbos.dev/golang/reference/methods), [configuration](https://docs.dbos.dev/golang/reference/configuration).

The actual compiled PostgreSQL DBOS dependency set consists of DBOS, google/uuid, pgx, pgerrcode, pgpassfile, pgservicefile, puddle, cron/v3 and the Go sync/text packages. Their source notices are MIT or BSD-family. The service vendors the pinned sources and copies upstream license/notice texts into the runtime image. The runtime uses the existing Identity PostgreSQL database, with its own workflow schema, and no externally hosted workflow service. Database backups use the existing whole-database dump path. Verify actual restoration of pending requests and workflow state before release qualification.

## Implementation sequence and acceptance gates

The following sequence is driven by the [Zonity Unit association plan](zonity-unit-association-plan.md) and its [163-case scenario catalogue](zonity-unit-workflow-scenarios.md). Registration of a policy key is distinct from implementing every operation described by that policy.

| Phase | Deliverables and checks |
| --- | --- |
| Shared foundation | Named, mode-validated policy revision, domain-neutral request and decision lifecycle, prerequisite-aware activation, optimistic versions, immutable requested payload, history and transactional event submission. The shared SDK, PostgreSQL and DBOS tests establish these mechanics. |
| Association and admission | Consolidate the effective Zonity Admin roster, replace the scalar unit selection with occupancy and ownership facts and Unit Admin grants, compound onboarding, selectable published units, owner/admin concurrency, scoped human review and voluntary withdrawal. Test real PostgreSQL and existing HTTP entrypoints. |
| Complete domain lifecycle | Implement the remaining named amendment, explicit move/transfer, conflict/endorsement, correction, nomination/acceptance, cancellation, revocation and parent recovery workflows. Preserve an existing grant until an approved replacement activates. Complete integration with the existing Zonity Admin Team and Staff management actions, inactive states and directory retirement. |
| Complete presentation | Customer onboarding, own associations, pending/approved states, Unit Admin review, Zonity Admin review and explicit leave/resign actions. Extend the workflow UI for the remaining lifecycle operations. Test desktop and mobile, both discovery entrypoints and work-session boundaries. |
| Reliable delivery and recovery | Connect committed approval events to authorized recipient notifications and deduplication, add retry/recovery visibility, exercise temporary failure, process interruption, backup/restore and upgrades. Validate offline operation, dependency notices and no cloud connectivity. |
| Full scenario qualification | Associate an executable behavioral test and recorded passing result with each of the 163 scenario IDs, including concurrency, access control, API contract receipts, UI tests, channel interactions, and backup/restore. Complete `make verify`, `make verify-api`, UI verification and release qualification for the selected clean-install build. |

## Concrete tests added for the first implementation increment

- `sdk/golang/approval` tests cover named policy revision, first-versus-existing-admin/owner decisions, prerequisite gates, optimistic review, immutable decisions, activation and withdrawal, and SQL event history.
- `sdk/golang/approval/durable` exercises transaction-coupled DBOS enqueue, rollback and execution against isolated local PostgreSQL.
- `TestUnitApprovalWorkflows` exercises simultaneous first-owner claims, an owner prerequisite for Unit Admin, subsequent Admin and ownership reviews, the same-unit reviewer boundary, self-review rejection, an already contested claim after prior-owner withdrawal, idempotent review and explicit occupancy withdrawal.
- `TestCompoundZonityUnitOnboarding` exercises first compound admission with both Admin requests, independent pending requests when a Zonity Admin already exists, later membership approval, duplicate submission and transactional rollback on an invalid unit.
- `TestZonityUnitDirectory` exercises the canonical HTTP workflow operations, authenticated access and reviewer audiences, selecting published units, stable IDs after label correction and retired unit rejection.
- Existing PostgreSQL admission tests continue to exercise concurrent membership-class admission and the canonical effective Zonity Admin roster.

The subsequent implementation adds the named membership amendments, explicit moves, ownership concerns and corrective decisions, authentic candidate acceptance, team recovery and revocation, scoped inbox delivery, audited policy reevaluation and actual PostgreSQL dump/restore with DBOS recovery. The integration tests use private PostgreSQL fixtures and exercise the domain operations and public HTTP boundaries. Browser tests cover the selectable move and review controls.

## Scenario-level test ledger

The [test evidence ledger](zonity-unit-workflow-test-evidence.md) maps all 163 scenarios to behavioral test groups. The signed clean-install qualification and real external-channel delivery checks are separate release checks. The operator creation-proposal review accepts or rejects a request without creating a GeoData boundary.

Local API qualification validated 1,676 exchanges, including 231 measured operations and all 228 required operation inventories. The subsequent full coverage gate passed with the pinned local MinIO and NATS fixtures, disposable PostgreSQL clusters and PostGIS enabled. The approval SDK maintains its existing coverage threshold, and the embedded DBOS runtime package has an independent measured coverage baseline. The installed-appliance checks remain part of signed release qualification.
