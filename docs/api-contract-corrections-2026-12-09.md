# Reviewed API contract corrections — 2026-12-09

The consolidation gate found two declaration errors. These corrections describe
the intended existing behavior; they do not change request bodies, URLs, response
status codes, actor authorization, or the default automatic approval workflow.
The v1 baseline was updated explicitly for the 24 existing operations below.
No unrelated baseline entry was regenerated. The two new overview/statistics APIs
are additive and were not inserted into the historical baseline.

## Commerce prerequisites

Compiled commerce declares `required_capabilities: [commerce]`. The module/API
agreement guard checks every offering-owner operation, including ordinary APIs
and operator proxies without an application annotation. Missing owner mapping or
required capability fails local verification.

Thirteen operations previously omitted their commerce prerequisite:

```text
discoverCustomerOfferings, createCustomerOrder, getCustomerOrder,
listProviderConfigurations, createProviderConfiguration,
getProviderConfiguration, updateProviderConfiguration,
publishProviderConfiguration, archiveProviderConfiguration,
draftProviderConfiguration, listConfigurationCoverage,
addConfigurationCoverage, deleteConfigurationCoverage
```

Three operator operations retain `provider-management` and additionally declare
`commerce`: `listOperatorOfferingCoverage`, `removeOperatorCoverageRestriction`,
and `restrictOperatorOfferingCoverage`. Foundation-only profiles continue to
serve participation and operator availability while commerce handlers are absent.

## Automatic reviewer identity

`OfferingAccessRequest.reviewed_by` accepts a validated human identifier or the
exact constant `system:approval-policy`, which the default policy already returns.
Requested-by identifiers remain human-only. Negative schema tests reject arbitrary
system actors and invalid identifiers; real HTTP receipts exercise both automatic
and manual decisions.

The shared response correction affects eight existing operations:
`listOperatorOfferingAccessRequests`, `reviewOperatorOfferingAccessRequest`,
`listOfferingCatalog`, `updateOfferingCatalog`, `listProviderOperatorOfferings`,
`listProviderOfferingAccess`, `setProviderOfferingAccess`, and
`requestProviderOfferingAccess`. It also applies to the new overview response.

The baseline update checks the pre-correction fingerprints, limits changes to
these reviewed operations, and preserves all other inventory fields except the
intentional capability declarations and resulting contract fingerprints. Final
qualification requires new receipts and coverage from the final source tree;
older receipts are diagnostic evidence only.
