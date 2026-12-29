# Zonity unit numbering plan

| | |
| --- | --- |
| Status | Implemented scope |
| Scope | Numbering templates, bulk generation, directory maintenance and member unit selection |
| Owners | Application Identity and the shared Operator, Zonity Admin Team and customer workspaces |

## 1. Product intent

Maintain one authoritative residential unit directory per Zonity. An operator
should be able to establish the numbering style and generate the entire known
directory in a few operations, even for hundreds of plots or apartments. The
Zonity Admin Team can extend and correct it as the community grows. Members
choose a valid unit from the published directory when completing their Zonity
profile.

Build on the existing directory in Application Identity and the shared
[`unitlocator`](../sdk/golang/unitlocator/README.md) formatter. Both apartment
and plotted layouts use the same naming model, generation workflow, validation
and directory. Layout determines the examples and initial field values.

## 2. Unified naming convention

Use these three terms in the UI, documentation and APIs where human-facing
names appear.

| Term | Meaning |
| --- | --- |
| **Unit prefix** | Identifies the building, block, tower, wing, plot or other premise within a Zonity. |
| **Unit suffix** | Identifies a flat, home or portion within that prefix. |
| **Unit name** | The complete identifier shown to a member, formed by joining the prefix and suffix with a hyphen. |

The hyphen is the reserved separator. Store both components as strings so
letters and intentional leading zeroes can be preserved. Use an opaque stable
unit ID for references. A unit name is unique within its Zonity, and the same
suffix can occur under different prefixes.

| Layout | Unit prefix | Unit suffix | Unit name |
| --- | --- | --- | --- |
| Apartment, block | `A` | `101` | `A-101` |
| Apartment, tower | `T12A` | `308` | `T12A-308` |
| Apartment, named building | `Maple` | `102` | `Maple-102` |
| Apartment, block and tower | `A T2` | `308` | `A T2-308` |
| Apartment, one unnamed building | `SB` | `001` | `SB-001` |
| Plotted | `295` | `001` | `295-001` |
| Plotted, additional home | `295` | `002` | `295-002` |

Use the actual building or plot code that the community recognizes. If the
prefix is formed from phase, block and tower, combine those components into
one prefix. A single unnamed building uses `SB` (Single Building), and keeps
that prefix if the Zonity expands. A descriptive building or plot name can be
recorded as an optional label when needed. When an original local identifier
contains the reserved hyphen, preserve the local name as a label and agree on
a compatible unique code for its prefix or suffix.

### Numeric suffix convention

The default numeric numbering template uses at least three digits. Pad a
generated or newly entered numeric suffix to a minimum width of three, and
increase its length naturally as its numeric value grows. For the standard
numeric template, `1`, `01` and `001` identify the same canonical suffix.
`000` is invalid. A four-digit value such as `1001` is valid. There is no
fixed requirement that suffixes have three or four digits.

Where floor-based numbering is used, the floor is followed by two digits for
the unit on that floor. The ground floor is floor zero. For example, a
floor/door convention with one to four units per floor produces these names.

| Floor | Unit within floor | Suffix |
| ---: | ---: | --- |
| 0 | 1 | `001` |
| 1 | 1 | `101` |
| 9 | 1 | `901` |
| 10 | 1 | `1001` |
| 12 | 3 | `1203` |

For a floor-based numeric generator, calculate `floor * 100 + door`, with
door numbers from 1 through 99, then apply the same minimum-three-digit
formatting. This is a convenience for Zonities whose actual numbering scheme
uses floors. Numeric ranges can also represent other local numbering systems.

Some existing communities use identifiers such as `03A`, `G02`, or a specific
local padding convention. Preserve their published names and stable IDs
during directory maintenance. New generation uses numeric suffix ranges for
every layout. Legacy numbering settings remain readable for compatibility.

## 3. One generation workflow

Use **Unit numbering** within the selected Zonity's **Units** page, shared by
the operator and authorized Zonity admins. The primary actions are to set up
prefixes, define suffix ranges, generate a preview, and review and publish.

### Step 1. Unit prefixes

Let the operator choose the layout (Apartment or Plotted) and establish the
list of prefixes. Use inclusive ranges of complete prefix codes. For a single
value, enter the same code in both fields, such as `295` to `295` or `SB` to `SB`.
A range can also advance a single letter (`A` to `C`) or the numeric part
of a common prefix (`T1` to `T8`). Preserve intentional leading zeroes in
the prefix format.

For example, a plotted Zonity with plots 1 through 150 and 201 through 250
has 200 valid prefixes. A building complex may have `A`, `B`, and `C`, or a
series `T1` through `T8`. Generate the full known list of prefixes in one
operation. Add more ranges for discontinuous numbering. Clear unused input rows
and remove individual generated units or prefixes during review. Extend the
reviewed directory with further ranges as needed.
The prefix list is managed by the operator or Zonity Admin. The owning
operator retains directory management regardless of Admin Team status. See the
[operator authority plan](zonity-operator-authority-plan.md).

### Step 2. Unit suffixes

Use inclusive **From** and **To** ranges. Allow multiple ranges and allow the
same starting and ending value. Apply suffix ranges to all or selected
prefixes, with different ranges for groups that have different numbering.

For a plotted layout, prefill the same range controls with `001` to `001`.
The operator can edit or extend the range before generating. This produces the
first unit under every selected plot prefix through the common generator. For
example, prefixes 1 through 300 and range `001` to `001` produce 300 unit
names, from `1-001` through `300-001`. Expanding the suffix range for plot
`295` to `001` through `002` adds `295-002` and retains `295-001`.

For an apartment complex with prefixes A, B and C, one possible set of suffix
ranges is `101` to `104`, `201` to `204`, and `301` to `304`. Applying these
three ranges to all three prefixes produces 36 units. The operator can add
more ranges, select a subset of prefixes, or exclude units that do not exist.

Offer a floor-based range helper within the same range editor for repeated
door numbers across floors. For example, floors 1 to 12 with doors 1 to 4
expand into 12 inclusive suffix ranges, including `901` to `904`, `1001` to
`1004`, and `1201` to `1204`. The common range generator consumes the resulting
ranges. This avoids expanding `901` to `1001` as a single continuous range
when the intermediate numbers are not actual flat identifiers.

All generated units use the same validation and publish operation. A single
entry is a range whose endpoints are equal. The plotted preset and
repeated-floor helper both populate the same numeric range fields.
Unused range rows can be cleared before generation. Remove specific generated
units during review.

### Step 3. Review and publish units

Show a naturally sorted preview of the combined unit names before saving.
For example, `2-001` sorts before `10-001`, and `A-901` before `A-1001`.
Show the total, how many are new, existing and excluded, and any invalid
entries. Keep the complete draft searchable and usable on mobile even for
large communities.

- Generate more ranges into the same draft. Reuse existing unit names and IDs
  when ranges overlap. Deduplicate overlapping ranges and show ignored
  duplicates. Flag genuinely conflicting identifiers for correction.
- Let the operator select the units to publish, remove an invalid draft name,
  remove a group of names, or add an exceptional unit to the draft. The final
  reviewed list is authoritative.
- Remember explicitly excluded combinations for the numbering scheme so that
  extending or regenerating a range does not silently restore them. An
  authorized editor can explicitly restore an exclusion after review.
- Provide an explicit **Remove from unit list** action for published units.
  Treat this as retirement for existing units, preserving their IDs and past
  membership links. Show linked members that require review. Separate draft
  removal from the lifecycle of an already issued unit.
- Publish the reviewed changes against the directory revision being edited.
  If another operator or admin saves in the meantime, reload the updated
  directory and review the intended additions before publishing.

The operator can publish the complete known directory or establish the
numbering template and complete prefix list first, then extend the directory
as actual suffixes become known. A plotted layout can start with the default
single suffix for every prefix. An apartment layout with incomplete knowledge
can publish the known units and add more later. In both cases, only the
published active unit names are selectable by members.

## 4. Numbering template and validation

Save a template with each Zonity directory. The template records the layout,
published prefixes and applicable suffix format. Retain range definitions and
explicit exclusions as editable generation inputs. The materialized directory
is the authoritative list of active unit names. Changing a template or a
range requires review and publication of its resulting changes.

| Validation | Behavior |
| --- | --- |
| Prefix | Must be a valid, unique code within the Zonity. Each generated unit must use a prefix published by the operator or admin. |
| Numeric suffix | Positive integer in the default format, with a minimum of three digits and natural growth in length. |
| Existing local identifier suffix | Preserve already issued legacy values and validate individual maintenance through the common formatter. |
| Range | Inclusive, valid endpoints in ascending order, and a bounded expansion that can fit the directory. Equal endpoints are valid. |
| Duplicate | Case-insensitive uniqueness of the pair. Canonicalize the standard numeric suffix before testing uniqueness. Preserve already issued legacy IDs and names. |
| Existing units | Reuse their stable IDs when extending ranges. Preserve references during explicit corrections and retirement. |
| Exclusions | Prevent implicit reactivation when regenerating or extending a range. |
| Member selection | Accept only a published, active unit ID belonging to the member's eligible Zonity. |

Run authoritative validation in Application Identity, including the directory
revision, scope and permissions. A UI preview is for review and must agree
with the server's generation and validation behavior. Estimate the count
before expansion, reject invalid or excessive ranges before materializing
them, and impose documented safe directory and request-size limits.

The current directory implementation requires at least one unit for every
prefix and caps premises at 100 and units at 2,500. Those restrictions need
review for larger plotted layouts and numbering templates with incomplete
suffixes. Verify the capacity and request size with realistic large
communities, including hundreds of plots and several thousand units. The implementation allows up to
2,000 prefixes and 10,000 units per directory with a 2 MiB management request limit. Use
search, paging and bounded previews so the operator and member can navigate
the same directory without one form per prefix or thousands of tiles loaded
at once.

## 5. Member experience and correction

In the customer workspace, show **Your unit** for the active Zonity membership.
Let a member search or select their known prefix, then select an active
complete unit name within that prefix. Show the resulting unit name in the
confirmation and membership profile. Use a simple searchable list with
prefix filtering for larger communities.

The member can choose only a published valid unit. There is no unrestricted
member creation of prefixes or suffixes. When their unit is missing, provide
**Report a missing unit**, scoped to the member's current Zonity. Select an
existing prefix, enter the proposed suffix, and preview the formatted unit
name using the published template. Apply format and duplicate checks before
accepting the report. If an active match exists, let the member select it
immediately. If the prefix itself is missing, request a correction from the
Zonity Admin or operator through the existing support path.

For a structurally valid missing unit, deduplicate repeated reports and
present the proposed name and any relevant exclusion or retirement to an
authorized editor. The editor verifies the actual unit and incorporates the
correction into the common generation, review and publish workflow. The
system can then resolve reports against the newly published unit and let the
member confirm it. A report by itself does not insert a selectable unit.

Automated format validation and presence in the published directory establish
that the unit number is structurally valid and recognized by the Zonity.
They cannot establish a member's ownership or occupancy of that physical
unit. The current selection is a self-reported membership profile detail.
If verified occupancy is required, plan a separate trusted roster or
unit-specific invitation/verification mechanism. Multiple legitimate
members can be associated with the same unit. Unit selection must not grant
independent membership approval or work permissions.

## 6. Authorization and data ownership

| Actor | Allowed actions |
| --- | --- |
| Operator | Establish the numbering template and prefixes for an owned Zonity. Generate, review, publish, extend, correct or retire its units. |
| Active Zonity Admin | Use the same editor and validation within the assigned Zonity. Resolve missing-unit reports through directory corrections. |
| Resident member | Read the active directory of their eligible membership, select a published unit and report a missing suffix for review. |

Use the existing authorization boundary. Staff and service providers follow
their existing role permissions. Keep the actor, Zonity, directory revision
and timestamp for directory edits and reports. Enforce membership and Zonity
scope server-side, including concurrent edits. Avoid exposing member names,
phone numbers or occupancy in the directory picker.

GeoData remains authoritative for Zonity identity and ownership. Application
Identity owns the template, directory, revisions and membership-unit links.
Zonapps consume stable unit identities and the canonical unit name through
the platform contract. The shared unit formatter remains the authority for
joining the two identifiers.

## 7. API, implementation and compatibility approach

Reuse the existing management endpoints and the shared editor for both
operator and Admin Team audiences.

| Workflow | Existing API |
| --- | --- |
| Operator reads and publishes | `GET`, `PATCH /api/v1/operator/providers/unit-directory` |
| Zonity Admin reads and publishes | `GET`, `PATCH /api/provider/v1/office/unit-directory` |
| Customer lists and selects | `GET`, `PUT /api/app/v1/onboarding/units` |

Extend the management contract with the template, range definitions and
reviewed additions/removals as needed. Keep generation and publication as one
management workflow. Add search/paging parameters to existing list operations
where needed. Implement missing-unit reporting as a small scoped operation
under the same unit directory domain, with deduplication and resolution through
the regular management editor. Avoid separate endpoints or business logic for
apartments, plotted layouts, default suffixes and floor ranges.

The current directory stores a revisioned JSON document in
`identity_unit_directories` and a membership's stable unit ID separately.
The implementation must preserve existing published unit IDs, names,
retirements and membership references. Infer a compatible template for legacy
directories and let an authorized editor establish new generation inputs
without renumbering existing records. Select a storage and paging approach
that safely supports the verified directory size while preserving the API
and audit semantics.

Synchronize the source OpenAPI specification, generated artifacts, clients
and API scenarios when implementing the feature. No real appliance data or
release configuration changes are part of this planning document.

## 8. Acceptance scenarios

| Scenario | Expected outcome |
| --- | --- |
| Plot prefixes 1–300, suffix `001`–`001` | 300 distinct names with `001` as each initial suffix. |
| Discontinuous plot prefixes 1–150 and 201–250 | 200 prefixes with the gap excluded. |
| Multiple apartment prefixes and suffix ranges | Cross-product of selected prefixes and their assigned ranges, with independent groups where needed. |
| Same start and end | Exactly one suffix is produced. |
| Floors 9 and 10, doors 1–4 | `901`–`904` and `1001`–`1004` only. |
| Numeric `1`, `01`, `001` | One canonical suffix, `001`, under the standard numeric template. |
| Previously published local `03A` or `G02` | Existing names and IDs remain available. New generation uses numeric suffix ranges. |
| Prefix `SB` to `SB`, or `295` to `295` | One prefix is generated through the range workflow. |
| Prefix `A` to `C`, or `T01` to `T03` | Three successive prefixes are generated. |
| Duplicate and overlapping ranges | Existing units retained and duplicate combinations deduplicated. |
| Remove one invalid generated unit, then expand range | Excluded unit remains excluded until explicitly restored. |
| Generate additional portions under plot `295` | `295-001` remains and the reviewed additions receive their own IDs. |
| Correct or retire a published unit | Existing membership references remain traceable. Only active units are selectable. |
| Member selects someone else's Zonity or an unpublished unit | Server rejects the selection. |
| Member reports a missing suffix | Format checks, duplicate handling and scoped review apply. Only publication makes it selectable. |
| Simultaneous operator/Admin edits | Revision conflict is detected and the latest directory is preserved. |
| Larger plotted directory | Hundreds of prefixes can be generated, browsed and extended without individual prefix forms. |

Verify the generator and formatter,
server-side directory and membership workflows, authorization and legacy data
compatibility, API contracts and operator, Admin Team and customer browser
journeys before considering delivery complete.
