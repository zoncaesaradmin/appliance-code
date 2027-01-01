# Zon appliance project guidance

## Product naming

- **Zon Appliance** is the operator-facing appliance and operations console.
- **Zonited** is the application platform and brand.
- **Zonapp** is a mini-app built for the Zonited platform. The developer kit uses
  the lowercase artifact name `zonapp-kit-v1.tar.gz`.
- A **zonity** is an individual geo-mapped community. Do not use “zonity” as
  the product name.
- **Zonity Admin Team** is the planned workspace for a Zonity's Admins and Staff.
  The [Admin Team ADR](docs/adr/0015-zonity-office.md) defines shared work sign-in,
  one work type per verified phone, roles and WhatsApp routing. The
  [implementation plan](docs/zonity-office-plan.md) covers the Internal provider cutover.

## Zonited brand palette

The canonical source is the maintained brand specification at
`~/zonited/zonited-brand-colors.md`. Keep these values in the UI design tokens
so future pages remain usable in an air-gapped build without fetching a theme
or font at runtime:

| Token | Value | Use |
| --- | --- | --- |
| `brand.primary` | `#7F1D3D` | Burgundy wordmark, headings, primary actions |
| `brand.secondary` | `#83AD8B` | Fresh Sage illustrations, icons, large accents |
| `brand.background` | `#FFF9F1` | Warm Cream page backgrounds |
| `text.primary` | `#3B2C2C` | Espresso body and primary text |
| `surface.default` | `#FFFFFF` | Cards, forms, tables |
| `surface.warm` | `#EAD9C6` | Borders, dividers, warm sections |
| `surface.sage` | `#E7F0E5` | Selected and subtle sage surfaces |
| `action.sage` | `#496D50` | Accessible sage text and controls |
| `accent.amber` | `#E6AC49` | Sparing decorative highlights |
| `state.success` | `#496D50` | Success states |
| `state.warning` | `#805300` | Warning states |
| `state.error` | `#B42318` | Error states |
| `state.info` | `#285EA8` | Informational states |

Use white text on Burgundy or Deep Sage. Do not use Fresh Sage for normal-size
text on Cream or White. Semantic colors are functional and must not be
replaced with Burgundy merely because it is the primary brand color.

The application UI owns this palette. The operator console may retain its
separate operational palette until a deliberate unification decision is made.
When adding an application page, extend the application tokens in
`appliance-ui/src/styles.css` and update
`appliance-ui/DESIGN.md` if the visual system changes.

Application identity is separate from appliance identity. Application pages
must never submit `/api/v1/auth/login`, accept operator usernames/passwords, or
reuse an operator session as an application session. The application session
contract is `domain=application` with `authMethod=mobile_otp`; the UI enables
it only when the bundled application identity service is available.

The application identity service now provides the local/test mobile OTP
contract. It remains fail-closed outside local/test until a reviewed SMS or
provider adapter is added; the installer generates its HMAC keys on the target.

The bundled application brand assets are the symbol marks, without the wordmark:
`appliance-ui/public/logo-circle.png` for compact UI identity and
`appliance-ui/public/logo-square.png` for
PWA/icon contexts. Do not substitute the operator mark on application pages.

## Platform repository contract

This repository is the product source in a single project:

- `zon-api` owns the public OpenAPI contract and contract validation tools.
- `zonapp-kit` owns the app SDK, starter, simulator and packaging tools.
- `appliance-code` owns product services, private API bindings, catalogs and Helm charts.
- `appliance-ui` owns the platform browser UI, HTTP server and OCI image.
- `appliance-ctl` owns `zonctl`, signed-bundle validation and target lifecycle.
- `appliance-release` builds/publishes the signed offline bundle and coordinates
  release verification.

The producer/consumer path is:

```text
product source → release-input → signed bundle → zonctl preload/Helm → running product
```

Every cross-repository contract change must update all affected producers,
consumers, tests and documentation. Run `make verify` in every edited repo.

## Identity and domain boundaries

- The bootstrap appliance administrator is a console administrator, not an
  operator staff member.
- Fresh initialization creates one persisted `default-operator-account`.
- Bootstrap operator credentials create a human operator user linked to that
  account. Multiple operator staff users share the account.
- General appliance users remain supported separately.
- `provider-svc` owns provider profiles, provider staff, provider roles and
  platform business-tool preferences.
- `offering-svc` owns platform offering definitions, operator availability,
  provider participation, approval history and existing generic commerce.
- Provider profile completion needs no approval. Offering participation is
  auto-approved and enabled by default for now; manual approval and history
  remain supported.
- Business tools are platform-wide and independent of operator offerings.
- The foundation has no water-can business logic. Future applications must be
  isolated modules or API consumers with their own data, rules and UI.
- Console, operator, provider and customer sessions are separate audiences.
  Hostnames select entrypoints but do not grant authorization.

## API, UI and application rules

- OpenAPI is the stable product boundary for UI, clients and services.
- Public domain contracts and common definitions live in `zon-api`. Private
  definitions and public implementation bindings live under `docs/openapi/source/`.
- Regenerate public contracts in `zon-api` and import the reviewed developer sources after API changes.
- Route APIs by stable service/domain prefixes rather than endpoint suffixes or
  per-offering routing exceptions.
- Do not expose SQL rows or copied membership tables as API contracts.
- Keep approval, operator availability, provider participation, provider
  enablement and application-specific business state distinct.
- After mutations, invalidate/refresh only the affected card, resource or
  bounded collection. Avoid full-page reloads and redundant fetches.
- Keep appliance/console colors separate from Zonited application colors for
  operator, provider and customer UI.

## Development and release workflow

- The production package is signed, pinned and air-gapped; runtime must not
  require public internet access.
- Local API tests and coverage are separate from deployment. Run them with
  `make verify-api` or the release runner's explicit `--verify-local` option.
- The normal release loop performs signed artifact, target health, UI and
  installed API checks, but does not run local coverage automatically.
- Fresh factory-reset installation is the current development data baseline;
  do not add historical application-data migration work unless requested.
- Do not run a real target/build-host release unless the user authorizes the
  exact command in the current chat.
