# Zon API developer contracts — 0.1.0

Generated from the owned OpenAPI sources. Regenerate with
`node scripts/api-contract.mjs bundle`; do not edit these files.

| File | Use |
| --- | --- |
| customer.openapi.json | Customer authentication, onboarding and commerce |
| provider.openapi.json | Provider authentication, profiles, staff, tools and offerings |
| operator.openapi.json | Operator login, shared session lifecycle and operations |
| console.openapi.json | Appliance administration and shared console APIs |
| platform.openapi.json | All public APIs |
| common.openapi.json | Reusable public schemas, parameters, responses and authentication definitions |

The files above reference common.openapi.json using relative file references.
Keep that file alongside them. The bundled/ directory provides the same five
contracts with all required definitions included for single-file tools and SDK
generation. Both forms are generated from the same definitions.

Private service operations and their unused definitions are excluded. Audience
bundles may share operations. Inclusion describes the interface; runtime login,
permissions, capabilities and resource ownership determine access.
Capability discovery is included in all client categories. Operator and console
clients share session/refresh/logout/password APIs while retaining distinct login.

Set the API base URL for your environment: appliance.local is a placeholder.
Provider/customer browser flows require their configured Origin and secure
cookie behavior; serving a new UI from another origin requires an explicit
deployment configuration decision. Console and operator credentials are separate.
The contract does not provision users, expose private services, or implement new
application business logic. Native MCP, OCI and streaming use their own protocols.

After deployment these files are served under /api-contracts/v1/. The complete
public single-file contract also remains at /api-contract-v1.json. A local copy
of this entire directory works offline; reference resolution needs no internet.
