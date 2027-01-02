# Zonity workflow acceptance test evidence

Each original scenario has an assigned verification lane. A listed test group documents relevant assertions already exercised; it does not imply that every expectation in the scenario is satisfied. Full-scenario acceptance remains open until its original expected outcome is verified, including notification delivery, UI and recovery wherever applicable.

| Test group | Existing test entry point |
| --- | --- |
| Admission and existing HTTP | TestPrivatePostgresOnboardingAndAdmissionHTTP, TestPrivatePostgresSerializesMembershipLimitsAcrossAccounts |
| Unit directory HTTP | TestZonityUnitDirectory |
| Compound onboarding and DBOS | TestCompoundZonityUnitOnboarding, TestCommittedApprovalEventRecoveredOnRestart |
| Scoped unit workflow transactions | TestUnitApprovalWorkflows |
| Shared policy and repository | TestEvaluate, TestResolvePolicyRevision, TestWorkflowLifecycle, TestRepositoryAtomicHistory, TestTransactionalApprovalEvent |
| Customer and provider UI | ApplicationWorkspacePage.test.tsx and browser onboarding, picker and review-surface fixtures |
| Existing team/work enrolment | TestOfficeAndProviderShareExclusiveWorkEnrollment |

| Scenario ID | Verification lane | Current core evidence |
| --- | --- | --- |
| ID-01 | Identity/discovery authorization and HTTP | Admission and existing HTTP |
| ID-02 | Identity/discovery authorization and HTTP | Dedicated scenario test pending |
| ID-03 | Identity/discovery authorization and HTTP | Admission and existing HTTP |
| ID-04 | Identity/discovery authorization and HTTP | Unit directory HTTP |
| ID-05 | Identity/discovery authorization and HTTP | Admission and existing HTTP |
| ID-06 | Identity/discovery authorization and HTTP | Admission and existing HTTP |
| ID-07 | Identity/discovery authorization and HTTP | Admission and existing HTTP |
| ID-08 | Identity/discovery authorization and HTTP | Dedicated scenario test pending |
| ID-09 | Identity/discovery authorization and HTTP | Unit directory HTTP |
| ID-10 | Identity/discovery authorization and HTTP | Unit directory HTTP |
| ID-11 | Identity/discovery authorization and HTTP | Dedicated scenario test pending |
| ID-12 | Identity/discovery authorization and HTTP | Dedicated scenario test pending |
| ID-13 | Identity/discovery authorization and HTTP | Unit directory HTTP |
| ID-14 | Identity/discovery authorization and HTTP | Unit directory HTTP |
| ID-15 | Identity/discovery authorization and HTTP | Admission and existing HTTP |
| ID-16 | Identity/discovery authorization and HTTP | Unit directory HTTP |
| ID-17 | Identity/discovery authorization and HTTP | Dedicated scenario test pending |
| M-01 | PostgreSQL admission and scoped membership | Compound onboarding and DBOS |
| M-02 | PostgreSQL admission and scoped membership | Dedicated scenario test pending |
| M-03 | PostgreSQL admission and scoped membership | Admission and existing HTTP |
| M-04 | PostgreSQL admission and scoped membership | Dedicated scenario test pending |
| M-05 | PostgreSQL admission and scoped membership | Compound onboarding and DBOS |
| M-06 | PostgreSQL admission and scoped membership | Scoped unit workflow transactions |
| M-07 | PostgreSQL admission and scoped membership | Scoped unit workflow transactions |
| M-08 | PostgreSQL admission and scoped membership | Scoped unit workflow transactions |
| M-09 | PostgreSQL admission and scoped membership | Scoped unit workflow transactions |
| M-10 | PostgreSQL admission and scoped membership | Dedicated scenario test pending |
| M-11 | PostgreSQL admission and scoped membership | Dedicated scenario test pending |
| M-12 | PostgreSQL admission and scoped membership | Admission and existing HTTP |
| M-13 | PostgreSQL admission and scoped membership | Admission and existing HTTP |
| M-14 | PostgreSQL admission and scoped membership | Admission and existing HTTP |
| M-15 | PostgreSQL admission and scoped membership | Dedicated scenario test pending |
| M-16 | PostgreSQL admission and scoped membership | Scoped unit workflow transactions |
| M-17 | PostgreSQL admission and scoped membership | Dedicated scenario test pending |
| M-18 | PostgreSQL admission and scoped membership | Dedicated scenario test pending |
| M-19 | PostgreSQL admission and scoped membership | Dedicated scenario test pending |
| M-20 | PostgreSQL admission and scoped membership | Dedicated scenario test pending |
| O-01 | PostgreSQL ownership decisions and conflict resolution | Scoped unit workflow transactions |
| O-02 | PostgreSQL ownership decisions and conflict resolution | Dedicated scenario test pending |
| O-03 | PostgreSQL ownership decisions and conflict resolution | Compound onboarding and DBOS |
| O-04 | PostgreSQL ownership decisions and conflict resolution | Dedicated scenario test pending |
| O-05 | PostgreSQL ownership decisions and conflict resolution | Compound onboarding and DBOS |
| O-06 | PostgreSQL ownership decisions and conflict resolution | Scoped unit workflow transactions |
| O-07 | PostgreSQL ownership decisions and conflict resolution | Scoped unit workflow transactions |
| O-08 | PostgreSQL ownership decisions and conflict resolution | Scoped unit workflow transactions |
| O-09 | PostgreSQL ownership decisions and conflict resolution | Dedicated scenario test pending |
| O-10 | PostgreSQL ownership decisions and conflict resolution | Dedicated scenario test pending |
| O-11 | PostgreSQL ownership decisions and conflict resolution | Dedicated scenario test pending |
| O-12 | PostgreSQL ownership decisions and conflict resolution | Dedicated scenario test pending |
| O-13 | PostgreSQL ownership decisions and conflict resolution | Dedicated scenario test pending |
| O-14 | PostgreSQL ownership decisions and conflict resolution | Dedicated scenario test pending |
| O-15 | PostgreSQL ownership decisions and conflict resolution | Dedicated scenario test pending |
| O-16 | PostgreSQL ownership decisions and conflict resolution | Dedicated scenario test pending |
| O-17 | PostgreSQL ownership decisions and conflict resolution | Dedicated scenario test pending |
| O-18 | PostgreSQL ownership decisions and conflict resolution | Scoped unit workflow transactions |
| O-19 | PostgreSQL ownership decisions and conflict resolution | Dedicated scenario test pending |
| O-20 | PostgreSQL ownership decisions and conflict resolution | Dedicated scenario test pending |
| O-21 | PostgreSQL ownership decisions and conflict resolution | Dedicated scenario test pending |
| O-22 | PostgreSQL ownership decisions and conflict resolution | Scoped unit workflow transactions |
| O-23 | PostgreSQL ownership decisions and conflict resolution | Dedicated scenario test pending |
| O-24 | PostgreSQL ownership decisions and conflict resolution | Scoped unit workflow transactions |
| O-25 | PostgreSQL ownership decisions and conflict resolution | Dedicated scenario test pending |
| A-01 | Scoped Admin and work-enrollment grants | Compound onboarding and DBOS |
| A-02 | Scoped Admin and work-enrollment grants | Compound onboarding and DBOS |
| A-03 | Scoped Admin and work-enrollment grants | Compound onboarding and DBOS, Scoped unit workflow transactions |
| A-04 | Scoped Admin and work-enrollment grants | Scoped unit workflow transactions |
| A-05 | Scoped Admin and work-enrollment grants | Compound onboarding and DBOS |
| A-06 | Scoped Admin and work-enrollment grants | Scoped unit workflow transactions |
| A-07 | Scoped Admin and work-enrollment grants | Scoped unit workflow transactions |
| A-08 | Scoped Admin and work-enrollment grants | Dedicated scenario test pending |
| A-09 | Scoped Admin and work-enrollment grants | Dedicated scenario test pending |
| A-10 | Scoped Admin and work-enrollment grants | Dedicated scenario test pending |
| A-11 | Scoped Admin and work-enrollment grants | Dedicated scenario test pending |
| A-12 | Scoped Admin and work-enrollment grants | Dedicated scenario test pending |
| A-13 | Scoped Admin and work-enrollment grants | Scoped unit workflow transactions |
| A-14 | Scoped Admin and work-enrollment grants | Existing team/work enrolment |
| A-15 | Scoped Admin and work-enrollment grants | Existing team/work enrolment |
| A-16 | Scoped Admin and work-enrollment grants | Existing team/work enrolment |
| A-17 | Scoped Admin and work-enrollment grants | Dedicated scenario test pending |
| A-18 | Scoped Admin and work-enrollment grants | Existing team/work enrolment |
| A-19 | Scoped Admin and work-enrollment grants | Dedicated scenario test pending |
| A-20 | Scoped Admin and work-enrollment grants | Scoped unit workflow transactions |
| A-21 | Scoped Admin and work-enrollment grants | Scoped unit workflow transactions |
| A-22 | Scoped Admin and work-enrollment grants | Dedicated scenario test pending |
| E-01 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-02 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-03 | Transactional amendments, withdrawal and replacement | Scoped unit workflow transactions |
| E-04 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-05 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-06 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-07 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-08 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-09 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-10 | Transactional amendments, withdrawal and replacement | Scoped unit workflow transactions |
| E-11 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-12 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-13 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-14 | Transactional amendments, withdrawal and replacement | Scoped unit workflow transactions |
| E-15 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-16 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-17 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-18 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-19 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-20 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-21 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-22 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-23 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| E-24 | Transactional amendments, withdrawal and replacement | Dedicated scenario test pending |
| P-01 | Policy, idempotency, concurrency and delivery | Shared policy and repository |
| P-02 | Policy, idempotency, concurrency and delivery | Shared policy and repository |
| P-03 | Policy, idempotency, concurrency and delivery | Shared policy and repository |
| P-04 | Policy, idempotency, concurrency and delivery | Shared policy and repository |
| P-05 | Policy, idempotency, concurrency and delivery | Scoped unit workflow transactions, Shared policy and repository |
| P-06 | Policy, idempotency, concurrency and delivery | Shared policy and repository |
| P-07 | Policy, idempotency, concurrency and delivery | Shared policy and repository |
| P-08 | Policy, idempotency, concurrency and delivery | Dedicated scenario test pending |
| P-09 | Policy, idempotency, concurrency and delivery | Compound onboarding and DBOS, Shared policy and repository |
| P-10 | Policy, idempotency, concurrency and delivery | Dedicated scenario test pending |
| P-11 | Policy, idempotency, concurrency and delivery | Dedicated scenario test pending |
| P-12 | Policy, idempotency, concurrency and delivery | Dedicated scenario test pending |
| P-13 | Policy, idempotency, concurrency and delivery | Scoped unit workflow transactions, Shared policy and repository |
| P-14 | Policy, idempotency, concurrency and delivery | Admission and existing HTTP, Compound onboarding and DBOS, Shared policy and repository |
| P-15 | Policy, idempotency, concurrency and delivery | Scoped unit workflow transactions, Shared policy and repository |
| P-16 | Policy, idempotency, concurrency and delivery | Scoped unit workflow transactions |
| P-17 | Policy, idempotency, concurrency and delivery | Compound onboarding and DBOS, Shared policy and repository |
| P-18 | Policy, idempotency, concurrency and delivery | Compound onboarding and DBOS, Shared policy and repository |
| P-19 | Policy, idempotency, concurrency and delivery | Compound onboarding and DBOS |
| P-20 | Policy, idempotency, concurrency and delivery | Dedicated scenario test pending |
| P-21 | Policy, idempotency, concurrency and delivery | Dedicated scenario test pending |
| P-22 | Policy, idempotency, concurrency and delivery | Dedicated scenario test pending |
| P-23 | Policy, idempotency, concurrency and delivery | Dedicated scenario test pending |
| P-24 | Policy, idempotency, concurrency and delivery | Dedicated scenario test pending |
| S-01 | Authorized API, isolation and directory lifecycle | Unit directory HTTP |
| S-02 | Authorized API, isolation and directory lifecycle | Unit directory HTTP |
| S-03 | Authorized API, isolation and directory lifecycle | Dedicated scenario test pending |
| S-04 | Authorized API, isolation and directory lifecycle | Dedicated scenario test pending |
| S-05 | Authorized API, isolation and directory lifecycle | Dedicated scenario test pending |
| S-06 | Authorized API, isolation and directory lifecycle | Dedicated scenario test pending |
| S-07 | Authorized API, isolation and directory lifecycle | Dedicated scenario test pending |
| S-08 | Authorized API, isolation and directory lifecycle | Dedicated scenario test pending |
| S-09 | Authorized API, isolation and directory lifecycle | Existing team/work enrolment |
| S-10 | Authorized API, isolation and directory lifecycle | Unit directory HTTP |
| S-11 | Authorized API, isolation and directory lifecycle | Dedicated scenario test pending |
| S-12 | Authorized API, isolation and directory lifecycle | Dedicated scenario test pending |
| S-13 | Authorized API, isolation and directory lifecycle | Dedicated scenario test pending |
| S-14 | Authorized API, isolation and directory lifecycle | Dedicated scenario test pending |
| S-15 | Authorized API, isolation and directory lifecycle | Unit directory HTTP |
| S-16 | Authorized API, isolation and directory lifecycle | Unit directory HTTP |
| S-17 | Authorized API, isolation and directory lifecycle | Unit directory HTTP |
| UX-01 | Customer/provider browser and channel | Customer and provider UI |
| UX-02 | Customer/provider browser and channel | Customer and provider UI |
| UX-03 | Customer/provider browser and channel | Customer and provider UI |
| UX-04 | Customer/provider browser and channel | Customer and provider UI |
| UX-05 | Customer/provider browser and channel | Customer and provider UI |
| UX-06 | Customer/provider browser and channel | Customer and provider UI |
| UX-07 | Customer/provider browser and channel | Customer and provider UI |
| UX-08 | Customer/provider browser and channel | Dedicated scenario test pending |
| OPS-01 | Signed install, recovery, offline and API qualification | Dedicated scenario test pending |
| OPS-02 | Signed install, recovery, offline and API qualification | Compound onboarding and DBOS |
| OPS-03 | Signed install, recovery, offline and API qualification | Dedicated scenario test pending |
| OPS-04 | Signed install, recovery, offline and API qualification | Shared policy and repository |
| OPS-05 | Signed install, recovery, offline and API qualification | Dedicated scenario test pending |
| OPS-06 | Signed install, recovery, offline and API qualification | Customer and provider UI |

163 scenario IDs tracked. 81 have associated core test evidence. 82 require dedicated scenario tests; associated cases also require review against all of their original acceptance criteria.
