# Geo operator consolidation

The operator account owns Geo authoring and snapshot publication. Use the existing operator sign-in for the map editor, registry and snapshots. Keep GeoData in its own service and database, with the same profile catalog and release packs.

## Implementation and delivery steps

1. Move the Geo documents under `/operator/geo`, `/operator/geo/zones`, and `/operator/geo/snapshots`. Remove the Geo login and use the operator login with a local return path. Expose Geo navigation when the editor capability and read permission are present. Retain the full-screen map and use the existing operator account and backend permissions.
2. Consolidate the Geo domain into one canonical collection and item API, shared by the operator and authenticated service clients. Replace RPC-style save and snapshot actions with resource operations. Keep the Geo service prefix, and place public operations in one source contract in `zon-api`. Generate the consumer contracts from this source and update the handler bindings, clients, route registration, and tests together.
3. Reuse the Geo snapshot SDK for publication and consumption. Support explicit local or published snapshot source selection with the existing appliance profile. The publisher owns its configured dataset prefix, and consuming deployments maintain local Geo data. Use an opt-in periodic or manually triggered synchronization, validate manifests and account scope, retain the last applied snapshot on failure, and skip already-applied content. Guard automatic application against removing referenced Zonity IDs. Keep all normal application queries local and preserve offline startup.
4. Keep Geo snapshot capture and restore component-owned. Published consumers reuse the verified Geo snapshot format, and full appliance recovery of a consumer captures its local geodata and receipt. Full recovery of an authoring appliance with externally hosted snapshot history still requires a verified external-history adapter. Preserve the existing failure guard until that adapter is qualified. Full appliance recovery remains subject to appliance administrator permissions.

## Verification

The operator can reach the editor from the operator home, return to the same page after a session expires, create and update boundaries, inspect the registry and publish or load snapshots. A non-member session cannot access management operations. Service consumers can search or resolve zones within their account using the same query contract. The snapshot consumer must keep its local data when the source is missing, invalid, or unavailable, and resuming synchronization must preserve stable UUIDs and application references.

Verify affected repositories locally, including operator navigation and both desktop and phone Geo journeys. The signed delivery contract and profile selection remain unchanged.
