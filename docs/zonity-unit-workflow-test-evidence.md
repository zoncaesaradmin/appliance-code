# Zonity workflow acceptance test evidence

The catalogue maps every original scenario to executable local test evidence. Test groups include grouped acceptance cases, real PostgreSQL transactions, DBOS restart and backup restoration, scoped HTTP exchanges, and browser workflows. A listed group covers the indicated behavior; installed fresh-appliance qualification and actual channel delivery remain release checks.

| Test group | Existing test entry point |
| --- | --- |
| Admission and existing HTTP | TestPrivatePostgresOnboardingAndAdmissionHTTP, TestPrivatePostgresSerializesMembershipLimitsAcrossAccounts |
| Unit directory HTTP | TestZonityUnitDirectory |
| Compound onboarding and DBOS | TestCompoundZonityUnitOnboarding, TestCommittedApprovalEventRecoveredOnRestart |
| Scoped unit workflow transactions | TestUnitApprovalWorkflows |
| Shared policy and repository | TestEvaluate, TestResolvePolicyRevision, TestWorkflowLifecycle, TestRepositoryAtomicHistory, TestTransactionalApprovalEvent |
| Customer and provider UI | ApplicationWorkspacePage.test.tsx and browser onboarding, picker and review-surface fixtures |
| Existing team/work enrolment | TestOfficeAndProviderShareExclusiveWorkEnrollment |
| Additional PostgreSQL scenario cases | TestApprovalExistingScenarioAcceptance |
| Zonity lifecycle | TestZoneLifecycleScenarios |
| Unit lifecycle | TestUnitLifecycleScenarios |
| Concurrent and versioned approval lifecycle | TestApprovalPolicyRevisionAndPrerequisiteRaces, TestApprovalPeerRaceAndLiveReviewerAuthority, TestApprovalIndependentDecisionBeforeAdmission, TestApprovalLifecycleCommands, TestApprovalCancellationKeepsDependentHistory, TestApprovalDirectoryAndAssociationRaces |
| Durable notifications and restore | TestApprovalNotificationRecipientPrivacy, TestApprovalNotificationAtomicRetry, TestApprovalNotificationAndDBOSRestore |
| Identity continuity | TestVerifiedMobileSharesApplicationUserAcrossAudiences, TestCompoundZonityUnitOnboarding |
| Operator scope and proposals | TestOperatorZonityAdministratorPhoneIdentity, TestOperatorOfficeForwarding, TestZoneLifecycleScenarios/ID12_zone_creation_proposal_uses_manual_workflow |
| Local fresh schema and contract | TestCompoundZonityUnitOnboarding, TestApprovalExistingScenarioAcceptance; product API contract and packaging verification |
| Approval rollback and revision | TestRepositoryIdempotencyPolicyRevisionAndRollback, TestRepositoryRejectsInvalidWritesAndRollsBackEventFailure, TestAcceptanceEvidenceRevisionAndTerminalReplay, TestRuntimeInvalidConfiguration |
| Browser move, consent and review | dialogs.e2e.ts (unit move preserves current unit, invitation acceptance and ownership evidence); operator-zonities.e2e.ts (operator reviews creation proposal) |
| Geo visibility and recovery | TestPrivatePostgresOnboardingAndAdmissionHTTP, TestProviderZonitiesUseAuthoritativeAccountScope, TestOperatorZonityAdministratorPhoneIdentity |
| Authoritative directory lifecycle | TestZonityUnitDirectory, TestApprovalDirectoryAndAssociationRaces |

| Scenario ID | Verification lane | Current core evidence |
| --- | --- | --- |
| ID-01 | Identity/discovery authorization and HTTP | Admission and existing HTTP |
| ID-02 | Identity/discovery authorization and HTTP | Identity continuity |
| ID-03 | Identity/discovery authorization and HTTP | Admission and existing HTTP |
| ID-04 | Identity/discovery authorization and HTTP | Unit directory HTTP |
| ID-05 | Identity/discovery authorization and HTTP | Admission and existing HTTP |
| ID-06 | Identity/discovery authorization and HTTP | Admission and existing HTTP |
| ID-07 | Identity/discovery authorization and HTTP | Admission and existing HTTP |
| ID-08 | Identity/discovery authorization and HTTP | Geo visibility and recovery |
| ID-09 | Identity/discovery authorization and HTTP | Unit directory HTTP, Additional PostgreSQL scenario cases |
| ID-10 | Identity/discovery authorization and HTTP | Unit directory HTTP, Additional PostgreSQL scenario cases |
| ID-11 | Identity/discovery authorization and HTTP | Additional PostgreSQL scenario cases, Authoritative directory lifecycle |
| ID-12 | Identity/discovery authorization and HTTP | Browser move, consent and review, Operator scope and proposals, Zonity lifecycle |
| ID-13 | Identity/discovery authorization and HTTP | Unit directory HTTP, Authoritative directory lifecycle |
| ID-14 | Identity/discovery authorization and HTTP | Unit directory HTTP |
| ID-15 | Identity/discovery authorization and HTTP | Admission and existing HTTP |
| ID-16 | Identity/discovery authorization and HTTP | Unit directory HTTP |
| ID-17 | Identity/discovery authorization and HTTP | Operator scope and proposals |
| M-01 | PostgreSQL admission and scoped membership | Compound onboarding and DBOS |
| M-02 | PostgreSQL admission and scoped membership | Additional PostgreSQL scenario cases |
| M-03 | PostgreSQL admission and scoped membership | Admission and existing HTTP |
| M-04 | PostgreSQL admission and scoped membership | Additional PostgreSQL scenario cases |
| M-05 | PostgreSQL admission and scoped membership | Compound onboarding and DBOS |
| M-06 | PostgreSQL admission and scoped membership | Scoped unit workflow transactions |
| M-07 | PostgreSQL admission and scoped membership | Scoped unit workflow transactions |
| M-08 | PostgreSQL admission and scoped membership | Scoped unit workflow transactions |
| M-09 | PostgreSQL admission and scoped membership | Scoped unit workflow transactions |
| M-10 | PostgreSQL admission and scoped membership | Additional PostgreSQL scenario cases |
| M-11 | PostgreSQL admission and scoped membership | Additional PostgreSQL scenario cases |
| M-12 | PostgreSQL admission and scoped membership | Admission and existing HTTP |
| M-13 | PostgreSQL admission and scoped membership | Admission and existing HTTP |
| M-14 | PostgreSQL admission and scoped membership | Admission and existing HTTP |
| M-15 | PostgreSQL admission and scoped membership | Additional PostgreSQL scenario cases, Concurrent and versioned approval lifecycle |
| M-16 | PostgreSQL admission and scoped membership | Scoped unit workflow transactions |
| M-17 | PostgreSQL admission and scoped membership | Additional PostgreSQL scenario cases |
| M-18 | PostgreSQL admission and scoped membership | Additional PostgreSQL scenario cases |
| M-19 | PostgreSQL admission and scoped membership | Additional PostgreSQL scenario cases |
| M-20 | PostgreSQL admission and scoped membership | Zonity lifecycle |
| O-01 | PostgreSQL ownership decisions and conflict resolution | Scoped unit workflow transactions |
| O-02 | PostgreSQL ownership decisions and conflict resolution | Additional PostgreSQL scenario cases |
| O-03 | PostgreSQL ownership decisions and conflict resolution | Compound onboarding and DBOS |
| O-04 | PostgreSQL ownership decisions and conflict resolution | Additional PostgreSQL scenario cases |
| O-05 | PostgreSQL ownership decisions and conflict resolution | Compound onboarding and DBOS |
| O-06 | PostgreSQL ownership decisions and conflict resolution | Scoped unit workflow transactions |
| O-07 | PostgreSQL ownership decisions and conflict resolution | Scoped unit workflow transactions |
| O-08 | PostgreSQL ownership decisions and conflict resolution | Scoped unit workflow transactions |
| O-09 | PostgreSQL ownership decisions and conflict resolution | Concurrent and versioned approval lifecycle |
| O-10 | PostgreSQL ownership decisions and conflict resolution | Concurrent and versioned approval lifecycle |
| O-11 | PostgreSQL ownership decisions and conflict resolution | Concurrent and versioned approval lifecycle |
| O-12 | PostgreSQL ownership decisions and conflict resolution | Concurrent and versioned approval lifecycle |
| O-13 | PostgreSQL ownership decisions and conflict resolution | Additional PostgreSQL scenario cases |
| O-14 | PostgreSQL ownership decisions and conflict resolution | Additional PostgreSQL scenario cases |
| O-15 | PostgreSQL ownership decisions and conflict resolution | Additional PostgreSQL scenario cases |
| O-16 | PostgreSQL ownership decisions and conflict resolution | Additional PostgreSQL scenario cases |
| O-17 | PostgreSQL ownership decisions and conflict resolution | Additional PostgreSQL scenario cases |
| O-18 | PostgreSQL ownership decisions and conflict resolution | Scoped unit workflow transactions |
| O-19 | PostgreSQL ownership decisions and conflict resolution | Unit lifecycle |
| O-20 | PostgreSQL ownership decisions and conflict resolution | Additional PostgreSQL scenario cases |
| O-21 | PostgreSQL ownership decisions and conflict resolution | Additional PostgreSQL scenario cases |
| O-22 | PostgreSQL ownership decisions and conflict resolution | Scoped unit workflow transactions |
| O-23 | PostgreSQL ownership decisions and conflict resolution | Authoritative directory lifecycle |
| O-24 | PostgreSQL ownership decisions and conflict resolution | Scoped unit workflow transactions |
| O-25 | PostgreSQL ownership decisions and conflict resolution | Additional PostgreSQL scenario cases |
| A-01 | Scoped Admin and work-enrollment grants | Compound onboarding and DBOS |
| A-02 | Scoped Admin and work-enrollment grants | Compound onboarding and DBOS |
| A-03 | Scoped Admin and work-enrollment grants | Compound onboarding and DBOS, Scoped unit workflow transactions |
| A-04 | Scoped Admin and work-enrollment grants | Scoped unit workflow transactions |
| A-05 | Scoped Admin and work-enrollment grants | Compound onboarding and DBOS |
| A-06 | Scoped Admin and work-enrollment grants | Scoped unit workflow transactions, Additional PostgreSQL scenario cases |
| A-07 | Scoped Admin and work-enrollment grants | Scoped unit workflow transactions |
| A-08 | Scoped Admin and work-enrollment grants | Additional PostgreSQL scenario cases |
| A-09 | Scoped Admin and work-enrollment grants | Additional PostgreSQL scenario cases |
| A-10 | Scoped Admin and work-enrollment grants | Additional PostgreSQL scenario cases |
| A-11 | Scoped Admin and work-enrollment grants | Browser move, consent and review, Concurrent and versioned approval lifecycle, Zonity lifecycle |
| A-12 | Scoped Admin and work-enrollment grants | Browser move, consent and review, Concurrent and versioned approval lifecycle, Zonity lifecycle |
| A-13 | Scoped Admin and work-enrollment grants | Scoped unit workflow transactions, Concurrent and versioned approval lifecycle |
| A-14 | Scoped Admin and work-enrollment grants | Existing team/work enrolment |
| A-15 | Scoped Admin and work-enrollment grants | Existing team/work enrolment |
| A-16 | Scoped Admin and work-enrollment grants | Existing team/work enrolment |
| A-17 | Scoped Admin and work-enrollment grants | Additional PostgreSQL scenario cases, Zonity lifecycle |
| A-18 | Scoped Admin and work-enrollment grants | Existing team/work enrolment |
| A-19 | Scoped Admin and work-enrollment grants | Additional PostgreSQL scenario cases, Zonity lifecycle |
| A-20 | Scoped Admin and work-enrollment grants | Scoped unit workflow transactions, Additional PostgreSQL scenario cases, Concurrent and versioned approval lifecycle |
| A-21 | Scoped Admin and work-enrollment grants | Scoped unit workflow transactions |
| A-22 | Scoped Admin and work-enrollment grants | Additional PostgreSQL scenario cases, Concurrent and versioned approval lifecycle |
| E-01 | Transactional amendments, withdrawal and replacement | Zonity lifecycle |
| E-02 | Transactional amendments, withdrawal and replacement | Zonity lifecycle |
| E-03 | Transactional amendments, withdrawal and replacement | Scoped unit workflow transactions, Additional PostgreSQL scenario cases |
| E-04 | Transactional amendments, withdrawal and replacement | Unit lifecycle |
| E-05 | Transactional amendments, withdrawal and replacement | Unit lifecycle |
| E-06 | Transactional amendments, withdrawal and replacement | Unit lifecycle |
| E-07 | Transactional amendments, withdrawal and replacement | Additional PostgreSQL scenario cases |
| E-08 | Transactional amendments, withdrawal and replacement | Zonity lifecycle |
| E-09 | Transactional amendments, withdrawal and replacement | Zonity lifecycle |
| E-10 | Transactional amendments, withdrawal and replacement | Scoped unit workflow transactions, Additional PostgreSQL scenario cases |
| E-11 | Transactional amendments, withdrawal and replacement | Unit lifecycle |
| E-12 | Transactional amendments, withdrawal and replacement | Additional PostgreSQL scenario cases |
| E-13 | Transactional amendments, withdrawal and replacement | Unit lifecycle |
| E-14 | Transactional amendments, withdrawal and replacement | Scoped unit workflow transactions, Additional PostgreSQL scenario cases |
| E-15 | Transactional amendments, withdrawal and replacement | Concurrent and versioned approval lifecycle |
| E-16 | Transactional amendments, withdrawal and replacement | Authoritative directory lifecycle |
| E-17 | Transactional amendments, withdrawal and replacement | Unit lifecycle, Zonity lifecycle |
| E-18 | Transactional amendments, withdrawal and replacement | Unit lifecycle, Zonity lifecycle |
| E-19 | Transactional amendments, withdrawal and replacement | Additional PostgreSQL scenario cases |
| E-20 | Transactional amendments, withdrawal and replacement | Additional PostgreSQL scenario cases |
| E-21 | Transactional amendments, withdrawal and replacement | Additional PostgreSQL scenario cases, Concurrent and versioned approval lifecycle |
| E-22 | Transactional amendments, withdrawal and replacement | Unit lifecycle, Zonity lifecycle |
| E-23 | Transactional amendments, withdrawal and replacement | Zonity lifecycle |
| E-24 | Transactional amendments, withdrawal and replacement | Zonity lifecycle |
| P-01 | Policy, idempotency, concurrency and delivery | Shared policy and repository |
| P-02 | Policy, idempotency, concurrency and delivery | Shared policy and repository |
| P-03 | Policy, idempotency, concurrency and delivery | Shared policy and repository, Concurrent and versioned approval lifecycle |
| P-04 | Policy, idempotency, concurrency and delivery | Shared policy and repository, Concurrent and versioned approval lifecycle |
| P-05 | Policy, idempotency, concurrency and delivery | Scoped unit workflow transactions, Shared policy and repository |
| P-06 | Policy, idempotency, concurrency and delivery | Shared policy and repository, Concurrent and versioned approval lifecycle |
| P-07 | Policy, idempotency, concurrency and delivery | Shared policy and repository, Approval rollback and revision, Concurrent and versioned approval lifecycle, Durable notifications and restore |
| P-08 | Policy, idempotency, concurrency and delivery | Zonity lifecycle |
| P-09 | Policy, idempotency, concurrency and delivery | Compound onboarding and DBOS, Shared policy and repository |
| P-10 | Policy, idempotency, concurrency and delivery | Concurrent and versioned approval lifecycle |
| P-11 | Policy, idempotency, concurrency and delivery | Concurrent and versioned approval lifecycle |
| P-12 | Policy, idempotency, concurrency and delivery | Concurrent and versioned approval lifecycle, Durable notifications and restore |
| P-13 | Policy, idempotency, concurrency and delivery | Scoped unit workflow transactions, Shared policy and repository, Concurrent and versioned approval lifecycle |
| P-14 | Policy, idempotency, concurrency and delivery | Admission and existing HTTP, Compound onboarding and DBOS, Shared policy and repository, Approval rollback and revision, Concurrent and versioned approval lifecycle, Durable notifications and restore |
| P-15 | Policy, idempotency, concurrency and delivery | Scoped unit workflow transactions, Shared policy and repository, Approval rollback and revision, Concurrent and versioned approval lifecycle |
| P-16 | Policy, idempotency, concurrency and delivery | Scoped unit workflow transactions, Approval rollback and revision, Concurrent and versioned approval lifecycle |
| P-17 | Policy, idempotency, concurrency and delivery | Compound onboarding and DBOS, Shared policy and repository, Approval rollback and revision |
| P-18 | Policy, idempotency, concurrency and delivery | Compound onboarding and DBOS, Shared policy and repository, Durable notifications and restore |
| P-19 | Policy, idempotency, concurrency and delivery | Compound onboarding and DBOS |
| P-20 | Policy, idempotency, concurrency and delivery | Unit lifecycle |
| P-21 | Policy, idempotency, concurrency and delivery | Concurrent and versioned approval lifecycle |
| P-22 | Policy, idempotency, concurrency and delivery | Operator scope and proposals, Unit lifecycle |
| P-23 | Policy, idempotency, concurrency and delivery | Concurrent and versioned approval lifecycle, Durable notifications and restore |
| P-24 | Policy, idempotency, concurrency and delivery | Durable notifications and restore |
| S-01 | Authorized API, isolation and directory lifecycle | Unit directory HTTP |
| S-02 | Authorized API, isolation and directory lifecycle | Unit directory HTTP |
| S-03 | Authorized API, isolation and directory lifecycle | Unit lifecycle |
| S-04 | Authorized API, isolation and directory lifecycle | Operator scope and proposals |
| S-05 | Authorized API, isolation and directory lifecycle | Durable notifications and restore |
| S-06 | Authorized API, isolation and directory lifecycle | Durable notifications and restore |
| S-07 | Authorized API, isolation and directory lifecycle | Unit lifecycle |
| S-08 | Authorized API, isolation and directory lifecycle | Concurrent and versioned approval lifecycle, Durable notifications and restore |
| S-09 | Authorized API, isolation and directory lifecycle | Existing team/work enrolment, Durable notifications and restore |
| S-10 | Authorized API, isolation and directory lifecycle | Unit directory HTTP, Authoritative directory lifecycle |
| S-11 | Authorized API, isolation and directory lifecycle | Authoritative directory lifecycle, Concurrent and versioned approval lifecycle |
| S-12 | Authorized API, isolation and directory lifecycle | Geo visibility and recovery |
| S-13 | Authorized API, isolation and directory lifecycle | Geo visibility and recovery |
| S-14 | Authorized API, isolation and directory lifecycle | Authoritative directory lifecycle, Concurrent and versioned approval lifecycle |
| S-15 | Authorized API, isolation and directory lifecycle | Unit directory HTTP, Authoritative directory lifecycle, Concurrent and versioned approval lifecycle |
| S-16 | Authorized API, isolation and directory lifecycle | Unit directory HTTP |
| S-17 | Authorized API, isolation and directory lifecycle | Unit directory HTTP |
| UX-01 | Customer/provider browser and channel | Customer and provider UI |
| UX-02 | Customer/provider browser and channel | Customer and provider UI |
| UX-03 | Customer/provider browser and channel | Customer and provider UI |
| UX-04 | Customer/provider browser and channel | Customer and provider UI |
| UX-05 | Customer/provider browser and channel | Customer and provider UI |
| UX-06 | Customer/provider browser and channel | Customer and provider UI, Browser move, consent and review |
| UX-07 | Customer/provider browser and channel | Customer and provider UI, Browser move, consent and review |
| UX-08 | Customer/provider browser and channel | Browser move, consent and review |
| OPS-01 | Signed install, recovery, offline and API qualification | Local fresh schema and contract |
| OPS-02 | Signed install, recovery, offline and API qualification | Compound onboarding and DBOS, Durable notifications and restore |
| OPS-03 | Signed install, recovery, offline and API qualification | Durable notifications and restore |
| OPS-04 | Signed install, recovery, offline and API qualification | Shared policy and repository, Concurrent and versioned approval lifecycle |
| OPS-05 | Signed install, recovery, offline and API qualification | Concurrent and versioned approval lifecycle |
| OPS-06 | Signed install, recovery, offline and API qualification | Customer and provider UI, Local fresh schema and contract |

All 163 scenario IDs have associated local test evidence. The previous 82 gaps have assigned behavioral tests. OPS-01 and the installed portion of OPS-06 remain subject to signed-bundle qualification on the subsequent clean reinstall. Notification assertions exercise the durable inbox and live recipient filtering. Actual external channel delivery follows the existing channel integration verification lane.

## Additional regression qualification

The release-readiness review extends the scenario evidence with the following checks:

| Concern | Executable evidence |
| --- | --- |
| Workflow callback enqueues a dependent event atomically | `TestCallbackCanEnqueueDependentEvent` |
| Extended transient failures, restart and bounded retry delay | `TestExhaustedStepRetriesRecoverAfterRestart`, `TestRetryBackoffIsBoundedAndReplayStable` |
| Concurrent workflow runtimes and recovery of interrupted work | `TestConcurrentRuntimesRecoverPendingEvents` |
| Workflow runtime does not expose database credentials | `TestRuntimeLoggerOmitsConnectionCredentials` |
| Personal unresolved requests and closed admission history remain discoverable across Zonities, including after rejection, withdrawal, reapplication and departure | `TestApprovalPersonalPendingRequests` and the browser admission reload, withdrawal and reapplication scenario |
| Reconciliation preserves its retry obligation under lock contention | `TestApprovalEventRetriesContendedCandidate` |
| A real DBOS callback activates a waiting domain request and enqueues the resulting event | `TestApprovalDurableReconciliationEnqueuesActivation` |
| Independent decisions and current account authority | `TestUnitApprovalIndependentDecisionsAndAccountScope` |
| A delayed voluntary withdrawal cannot remove a replacement grant | `TestUnitApprovalWithdrawalBoundToGrant` |
| A shared Zonity rejoin binds an association to the new member account | `TestUnitApprovalRejoinFromDifferentAccount` |
| Shared-Zonity membership exposes only authorized Admin request options | `TestMemberDirectoryZonityAdminEligibility` and the browser shared-Zonity eligibility checks |
| Concurrent duplicate creation submission and operator review | `TestZoneCreationDuplicateDoesNotBlockOperatorReview` |
| Updates to boot-time approval policy roll both consumers | `TestApprovalPolicyChangeRollsConsumers` |

Local qualification recorded 599 React tests and 180 browser tests, the full application-identity integration suite under the race detector, and 1,676 conforming API exchanges over 231 measured operations (228 required). The full platform verification also passed the HA tests using pinned MinIO and NATS and disposable PostgreSQL/PostGIS. All 75 Go package coverage requirements passed, with zero failed or skipped integration tests.
