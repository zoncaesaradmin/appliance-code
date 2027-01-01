# API product contract

The API is a supported interface for the UI, scripts, SDKs and other services.
Screens do not define API resource lifecycles or permissions. The work inventory
and verification lanes are recorded in the
[implementation plan](api-product-and-verification-plan.md).

## Sources and generated outputs

The public API contract is maintained in the independent `zon-api` repository. The
reviewed API and Zonapp Kit commits are imported with
`python3 scripts/developer-sources.py import ../zon-api ../zonapp-kit-src`.
The imported public artifacts, shared API validation tools, and app validator
are pinned by `scripts/package/developer-sources.lock.json`. Zon API also owns
the npm toolchain manifest and lockfile. The importer copies both files into
`scripts/api-contract/` at the same reviewed API revision. Dependency upgrades
are made in Zon API and imported together with the contract. The appliance
retains its private composition, route, scenario and provider-settings checks.
Its local npm installation uses the pinned toolchain and can run without a
sibling Zon API checkout. Verification and generation commands install the
toolchain for their duration and remove `node_modules` on exit.

The appliance composes the imported public contract with private operations and
components in `docs/openapi/source/domains/` and `source/shared.yaml`. The
`source/public-bindings.yaml` file supplies public operation implementation
registrations and upstream paths. The contract gate verifies the public
projection against the imported API. `x-zon` operation
metadata records the service owner, audience, visibility, permissions, and any
public/upstream mapping. These are policy descriptions checked against routing;
the authoritative runtime still enforces authentication and resource ownership.

Run these commands from the appliance-code root:

```sh
python3 scripts/run-api-contract-tools.py node scripts/api-contract.mjs bundle
make api-contract
```

`bundle` produces the combined specification and private documentation, and
checks the imported public JSON under `docs/openapi/public/` against the
pinned public API. Import the generated files and regenerate
the TypeScript client using the [UI contract import](https://github.com/zoncaesaradmin/appliance-ui#platform-dependency)
from the reviewed platform commit. The public document excludes private operations and unreferenced private
definitions; installation needs no external documentation server. Generated
outputs are checked in and must match the owned sources exactly.

### Categorized developer contracts and common definitions

Public common definitions and domain-specific definitions are maintained in
`zon-api/openapi/source/`. Zon API generates and validates the categorized
contracts, including the shared `common.openapi.json`. The appliance imports
these verified artifacts.

The generated developer directory is
`docs/openapi/public/api-contracts/v1/`. It contains:

| File | Client scope |
| --- | --- |
| `customer.openapi.json` | Customer login, onboarding and commerce |
| `provider.openapi.json` | Provider login, profiles, staff, tools and offerings |
| `operator.openapi.json` | Operator login, shared session lifecycle and operator APIs |
| `console.openapi.json` | Appliance administration and shared console APIs |
| `platform.openapi.json` | Complete public API |
| `common.openapi.json` | Public definitions reused by all categories |
| `bundled/<category>.openapi.json` | The same category with its definitions included |

The category files reference `./common.openapi.json` by relative `$ref`; distribute
them together. Security scheme names remain declared locally as references to
common definitions, as required by OpenAPI's named security requirements. The
`bundled/` variants are self-contained for tools accepting one input file. These
are generated representations of the same contract, not separate API versions.
Generation validates both forms offline and the contract gate rejects stale
outputs. Changes to a common definition automatically reach every relevant bundle.

Authentication endpoints with anonymous audiences are grouped by their application
path. Other shared operations can appear in multiple declared audience bundles.
Capability discovery is included in every client category. Operator and console
bundles both include session, refresh, logout and password APIs; login remains
audience-specific. This follows the existing runtime/client flows without changing
the API's authorization policy.
The union of customer/provider/operator/console contracts covers the complete
public contract; private operations and unused private definitions remain excluded
from every public export. The existing combined/private files remain internal
development artifacts. A new public surface with an unknown category fails export
until its client classification is defined.

The UI image's existing static-asset build includes this directory, served after
deployment at `/api-contracts/v1/`. `/api-contract-v1.json` remains the complete
public contract at its existing address. No service endpoint or authorization
rule is changed by categorization. Ingress and the development proxy reserve the
`/api` namespace at path boundaries (`/api` and `/api/...`); documentation paths
such as `/api-contract-v1.json` and `/api-contracts/...` reach the UI static host.
The chart tests cover LAN-IP/host routes, HTTPS, plaintext HTTP and Cloudflare
origin HTTP without allowing reserved API/protocol paths into the SPA.
To create a portable developer archive after
generation, run from the appliance-code root:

```sh
tar -czf /tmp/zon-platform-api-0.1.0.tar.gz \
  -C docs/openapi/public/api-contracts/v1 .
```

Use the contract's `info.version` in the archive name for each release. The
generated README explains relative references, runtime base-URL configuration,
audiences and browser Origin/cookie requirements. This archive is documentation
and client input; the signed appliance bundle remains the product distribution.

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
Bootstrap accounts remain optional: without credentials the installed verifier
runs public contract, version/profile and anonymous authorization checks, and
reports authenticated checks as unrun with warning status. Supplied credentials
must pass their applicable checks. Local full API coverage remains mandatory.
