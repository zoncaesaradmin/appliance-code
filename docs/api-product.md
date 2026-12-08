# API product contract

The API is a supported interface for the UI, scripts, SDKs and other services.
Screens do not define API resource lifecycles or permissions. The work inventory
and verification lanes are recorded in the
[implementation plan](api-product-and-verification-plan.md).

## Sources and generated outputs

Domain-owned OpenAPI sources live under `docs/openapi/source/domains/`; shared
schemas/security definitions live in `source/shared.yaml`. `x-zon` operation
metadata records the service owner, audience, visibility, permissions, and any
public/upstream mapping. These are policy descriptions checked against routing;
the authoritative runtime still enforces authentication and resource ownership.

Run these commands from the appliance-code root after provisioning the locked UI
tooling dependencies:

```sh
node scripts/api-contract.mjs bundle
make -C services/controlplane-ui ui-openapi-check
make api-contract
```

Regenerate TypeScript with `npm run openapi:types` in `services/controlplane-ui`
when wire definitions change. `bundle` produces the existing combined specification,
private API documentation, and the public JSON specification in the UI's static
assets. The public document excludes private operations and unreferenced private
definitions; installation needs no external documentation server. Generated
outputs are checked in and must match the owned sources exactly.

The validator and generators reuse the existing lockfile-provisioned OpenAPI and
JSON Schema tooling. References must resolve locally. No remote schema lookup,
runtime code fetch, or target-specific bundle identity is introduced.

## Evolving an operation

1. Describe its request, successful response, error responses, authentication,
   scope, permissions, capability requirements and semantic guarantees in its
   owned contract. Distinguish omitted/null/read-only values and bounded inputs.
2. Keep explicit transport requests separate from persistence inputs. Existing
   domain resource projections remain intentional response models, protected by
   schemas and response conformance; SQL row structures are not API responses.
3. Update the handler, public route mapping and scoped clients together. Preserve
   prefix ownership and private credential/network boundaries.
4. Test the real handler, rejected authority/input, persisted effects or rollback,
   dependencies and any retry/concurrency behavior. A mock agreeing with a client's
   invented URL does not establish API conformance.
5. Regenerate outputs and run the contract/full API gates. Review semantic changes
   as well as the machine diff before changing the versioned API baseline.

The initial compatibility baseline is an independent versioned snapshot of each
operation's semantic wire fingerprint, including referenced schemas and credential
scheme definitions. Descriptive prose can change and new operations can be added.
Existing operation shape or policy changes deliberately fail conservatively,
including some changes that could be compatible for a particular client. Review
those changes against their consumers, record the version decision, and update
the baseline explicitly in the same reviewed change. Do not automatically bless a
candidate at verification time. Database clean-install policy does not waive API
compatibility checks for an established baseline.

## Common HTTP behavior

Owned JSON APIs return Problem Details (`application/problem+json`) with `type`,
`title`, `status`, `code`, `instance`, and optional `detail`/`requestId`. Machine
codes are stable; titles and details are for people. Request correlation is also
returned in `X-Request-ID`. Clients retain codes/correlation without interpreting
English text. Never return raw SQL errors, dependency bodies or credentials.
MCP, OCI and streaming retain their native protocol contracts.

Authentication audience, account membership, staff role, action permission,
resource ownership, availability and capability selection are separate checks.
Hostname routing is not authorization. Provider/customer cookies and operator
bearer sessions retain their existing audience boundaries. Only authenticated
service intermediaries may supply trusted identity headers.

Catalog replacement is atomic and version-aware. Approval history/replay and
provider enablement are distinct; enabling cannot bypass an operator restriction.
Profile completion needs no approval. Business-tool preferences are independent
of operator offering availability. New-action eligibility and authorized historical
reads have different requirements.

## Evidence

Contract checks reject stale generation, invalid references, credential/schema
drift, missing route mappings and malformed HTTP exchanges. The checking tools
have their own negative regression tests. Full verification additionally requires
real private PostgreSQL tests, race checks, API workflows and measured coverage;
building an E2E executable alone is not execution evidence.

Coverage reports retain toolchain/source identity, test outcomes and per-package
statement counts. React coverage is separate from the Go UI server. Missing tools,
skipped mandatory tests, missing profiles and stale evidence cannot satisfy the
required full gate. Installed checks are capability-aware and run through the
public boundary only during an explicitly authorized appliance verification run.
