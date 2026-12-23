# Application identity

This service owns the Zonited application onboarding and identity-domain
contract. Mobile OTP challenge issuance, verification, and browser session
creation are owned by the `auth-service` capability. It is separate from the
appliance operator authentication API.

The public API is:

- `GET /api/app/v1/auth/capabilities` for the Auth Service's enabled authentication
  methods and delivery channels
- `POST /api/app/v1/auth/otp/challenges` with `{"phone":"+..."}`
- `POST /api/app/v1/auth/otp/verify` with `{"challenge_id":"...","code":"123456"}`
- `GET /api/app/v1/auth/session`
- `POST /api/app/v1/auth/logout`
- `GET /api/app/v1/onboarding/memberships` for the signed-in user's active
  zonity memberships
- Nearby-microzone responses include each active microzone's latitude, longitude, and
  calculated distance so onboarding clients can show a map confirmation.
- `POST /api/app/v1/onboarding/nearby` with a signed-in session or a
  short-lived channel discovery token and `{\"latitude\":…,\"longitude\":…}`
- `POST /api/app/v1/onboarding/join` with an authenticated session and a
  selected public microzone ID
- `POST /api/app/v1/onboarding/zone-requests` with an authenticated session
  and a requested zonity name
- Nearby discovery, microzone validation, and membership display read the
  authoritative Geo catalog through protected internal Geo APIs. Identity does
  not copy microzone names, coordinates, or geometry. The small
  `identity_zones` table remains only as an Identity-owned reference and
  membership anchor for join requests, memberships, and zonity
  administrators. Its current `zone_id`/`id` values are the Geo-created
  microzone IDs; they are not a separate application-generated Zonity ID.
  `identity_zones.zone_type` is a synchronized onboarding reference to the
  authoritative Geo zone classification. The Geo zone record owns the
  constrained values `residential` and `commercial`; Identity mirrors the
  value for join and membership responses and never derives it from geometry
  or coordinates. The legacy `join_radius_m` column is retained for schema
  compatibility. The shared onboarding policy supplies the active distance limit.

The public auth paths remain available through this service as a routing
boundary, but are always forwarded to the deployment-configured Auth Service
endpoint. The identity service also asks that endpoint to resolve an
authenticated principal for onboarding through the internal
`/internal/v1/auth/principal` endpoint; it does not implement OTP, session,
or browser-authentication storage itself. The Auth Service owns the local
development inbox and publishes the encrypted `event.identity.otp.requested`
event in integrated deployments.

Auth Service initializes the shared authentication tables. This service
initializes only onboarding/domain tables. Request rate-limit and internal
boundary keys are supplied by the installer through target-generated
Kubernetes Secrets; the plaintext keys are never logged or included in a bundle.

The identity schema now has the first generic application-principal slice:
the technical `default-operator-account` (display name `Default operator account`), server-side channel policies, keyed channel
subject mappings, and channel-bound short-lived sessions. A trusted adapter
may call `POST /internal/v1/application-principal/resolve` with
`{"operator_account_id":"default-operator-account","channel_id":"...","subject_id":"...","phone":"+..."}`
and the target-generated `X-Application-Identity-Key` header. The response
contains an opaque short-lived session token and a provider-neutral principal.
This endpoint is internal-only; provider verification and mapping stay in the
adapter, and the response contains no phone number or provider identifier.

The onboarding slice creates an identified user, returns up to five active
public microzones within a server-capped 10 km radius, reports whether the
submitted point is inside each returned boundary, and records a pending join
request. The application presents the selected area's zonity name; the
technical microzone ID is not a user-facing identity.
Joining and requesting a new zonity require the application session;
the channel discovery link alone is read-only. Join requests are accepted only
when the coordinates submitted for the join (browser GPS or a user-selected
map point) are within 10 km of the authoritative microzone center, the same
maximum distance used by nearby discovery. The identity database records those
coordinates with the server's original request time. Each join request selects
Resident or Non-resident. The membership stores the selected type and records
its activation time separately. Users can hold one active membership of each
type across operator accounts, in separate zonities. Existing records with no
type remain usable. An active member who submits another join for the same
zonity receives HTTP 409 with code already_member. Pending and declined
requests return the existing decision on retry. The original request and
membership records are preserved, and join coordinates stay internal to the
identity service. Requests are auto-approved
only when that microzone has no active zonity admin; otherwise they remain
pending for zonity admin review. There is no end-user zonity
creation API; creation is reserved for authorized operator staff in
the Geo workspace. Zone creation assigns the trusted operator-account context and
the zone type. Staff must explicitly classify a new zonity as `commercial`
when applicable; otherwise the Geo API defaults it to `residential`. The
technical operator-account fallback is `default-operator-account`; its display name is operator
configuration, not a tenant identifier embedded in application logic. The
Auth Service's web OTP flow remains
bound to the `customer-web` channel and keeps the existing public API contract.
The channel integration can use the same contract when its identity resolver
is configured; it passes only an opaque channel subject and normalized identity
attribute, never provider identities or caller-controlled user headers to
application APIs. A resolved channel interaction receives a short-lived
`/app/discover` link; the browser remains the authoritative location submitter.

For a local/test smoke test, an operator with access to the pod can retrieve a
pending code without exposing it publicly:

```sh
SOCKET=$(kubectl -n ace-core exec deploy/auth-service -- sh -c 'find /var/run/zon-auth -name inbox.sock -print -quit')
kubectl -n ace-core exec deploy/auth-service -- /auth-service take-code --socket "$SOCKET" --phone +919876543210
```
