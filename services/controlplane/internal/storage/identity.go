package storage

import "context"
import "time"

const DefaultOperatorAccountID = "default-operator-account"

// OperatorUserState is the lifecycle state of a local control-plane user.
type OperatorUserState string

const (
	OperatorUserStateActive   OperatorUserState = "active"
	OperatorUserStateDisabled OperatorUserState = "disabled"
)

// OperatorUser is a local appliance control-plane login. It is not an
// operator business account; an operator user becomes staff of an operator
// account through an OperatorAccountMembership.
// Usernames are immutable once created; DisplayName is the only mutable
// presentation attribute.
type OperatorUser struct {
	ID                string
	Username          string
	DisplayName       string
	State             OperatorUserState
	CredentialVersion int
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// PasswordCredential is the Argon2id-hashed local password for an operator user,
// stored separately from the operator profile so a future external identity
// provider can be linked without touching this table.
type PasswordCredential struct {
	OperatorUserID string
	Algorithm      string
	Params         string // JSON-encoded algorithm parameters recorded with the hash
	Salt           []byte
	Hash           []byte
	UpdatedAt      time.Time
}

// PasswordResetCredential is a single-use, time-limited, administrator-issued
// reset credential. Only its keyed digest is stored; LookupID is a
// non-secret value used to find the row before a constant-time digest
// comparison.
type PasswordResetCredential struct {
	ID             string
	OperatorUserID string
	LookupID       string
	Digest         []byte
	CreatedAt      time.Time
	ExpiresAt      time.Time
	UsedAt         *time.Time
}

// OperatorUserStore persists control-plane users and credential records.
type OperatorUserStore interface {
	Create(ctx context.Context, operator OperatorUser) error
	Get(ctx context.Context, id string) (OperatorUser, error)
	GetByUsername(ctx context.Context, username string) (OperatorUser, error)
	List(ctx context.Context) ([]OperatorUser, error)
	UpdateDisplayName(ctx context.Context, id, displayName string) error
	SetState(ctx context.Context, id string, state OperatorUserState) error
	BumpCredentialVersion(ctx context.Context, id string) error
	CountEnabledAdministrators(ctx context.Context, adminRoleID string) (int, error)

	SetPassword(ctx context.Context, cred PasswordCredential) error
	GetPasswordCredential(ctx context.Context, operatorUserID string) (PasswordCredential, error)

	CreatePasswordReset(ctx context.Context, cred PasswordResetCredential) error
	GetPasswordResetByLookupID(ctx context.Context, lookupID string) (PasswordResetCredential, error)
	MarkPasswordResetUsed(ctx context.Context, id string) error
}

// OperatorAccountState is the lifecycle state of a provider-facing operator
// organization. It is deliberately separate from the state of a human login.
type OperatorAccountState string

const (
	OperatorAccountStateActive   OperatorAccountState = "active"
	OperatorAccountStateDisabled OperatorAccountState = "disabled"
)

// OperatorAccountMembershipState is the lifecycle state of one user's link
// to an operator account. It is intentionally separate from the account's
// own lifecycle state so those transitions cannot be confused later.
type OperatorAccountMembershipState string

const (
	OperatorAccountMembershipStateActive   OperatorAccountMembershipState = "active"
	OperatorAccountMembershipStateDisabled OperatorAccountMembershipState = "disabled"
)

// OperatorAccount is the durable business boundary used to scope providers,
// offerings, and future operational areas. It has no password and is not a
// login identity.
type OperatorAccount struct {
	ID              string
	DisplayName     string
	State           OperatorAccountState
	CreatedByUserID string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// OperatorAccountMembership links one control-plane login to one operator
// business account. Multiple users may share one account; the account ID,
// never a user ID, is propagated to provider-facing services.
type OperatorAccountMembership struct {
	OperatorAccountID string
	OperatorUserID    string
	State             OperatorAccountMembershipState
	CreatedByUserID   string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// OperatorAccountStore persists operator organizations and their staff links.
type OperatorAccountStore interface {
	Create(ctx context.Context, account OperatorAccount) error
	Get(ctx context.Context, id string) (OperatorAccount, error)
	GetForUser(ctx context.Context, operatorUserID string) (OperatorAccount, error)
	ListUsers(ctx context.Context, operatorAccountID string) ([]OperatorUser, error)
	AddMembership(ctx context.Context, membership OperatorAccountMembership) error
}

// Permission is one entry in the fixed, published permission catalog.
type Permission struct {
	Name        string
	Description string
}

// Role is a named bundle of permissions. Built-in roles have stable IDs and
// names; only their effective permission set may change across versions.
type Role struct {
	ID        string
	Name      string
	BuiltIn   bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// RoleStore persists the permission catalog, roles, role-permission
// assignments, and operator-role assignments.
type RoleStore interface {
	UpsertPermission(ctx context.Context, p Permission) error
	ListPermissions(ctx context.Context) ([]Permission, error)

	UpsertRole(ctx context.Context, r Role) error
	Get(ctx context.Context, id string) (Role, error)
	GetByName(ctx context.Context, name string) (Role, error)
	List(ctx context.Context) ([]Role, error)
	Delete(ctx context.Context, id string) error

	SetRolePermissions(ctx context.Context, roleID string, permissionNames []string) error
	ListRolePermissions(ctx context.Context, roleID string) ([]string, error)

	AssignOperatorRole(ctx context.Context, operatorUserID, roleID string) error
	RemoveOperatorRole(ctx context.Context, operatorUserID, roleID string) error
	SetOperatorRoles(ctx context.Context, operatorUserID string, roleIDs []string) error
	ListOperatorRoles(ctx context.Context, operatorUserID string) ([]Role, error)
	ListOperatorsWithRole(ctx context.Context, roleID string) ([]string, error)
}

// APIToken is a long-lived, revocable, hashed-at-rest automation credential.
type APIToken struct {
	ID             string
	OperatorUserID string
	Name           string
	LookupID       string
	Digest         []byte
	Scopes         []string // nil means "inherit all owner permissions"
	CreatedAt      time.Time
	ExpiresAt      time.Time
	LastUsedAt     *time.Time
	RevokedAt      *time.Time
}

// TokenStore persists APIToken records.
type TokenStore interface {
	Create(ctx context.Context, t APIToken) error
	GetByLookupID(ctx context.Context, lookupID string) (APIToken, error)
	Get(ctx context.Context, id string) (APIToken, error)
	ListByOperator(ctx context.Context, operatorUserID string) ([]APIToken, error)
	Revoke(ctx context.Context, id string) error
	RevokeAllForOperator(ctx context.Context, operatorUserID string) error
	TouchLastUsed(ctx context.Context, id string, when time.Time) error
}

// SessionFamily is one interactive login's chain of rotating refresh
// credentials, bounded by an absolute lifetime regardless of activity.
type SessionFamily struct {
	ID                string
	OperatorUserID    string
	AuthDomain        string // authentication domain used at login (e.g. "local")
	DisplayName       string
	CreatedAt         time.Time
	LastUsedAt        time.Time
	AbsoluteExpiresAt time.Time
	RevokedAt         *time.Time
	RevokedReason     string
}

// RefreshCredential is the current and immediately-previous rotating
// refresh secret digest for one session family. Keeping one prior
// generation lets the store detect reuse of an already-rotated credential
// without keeping unbounded history.
type RefreshCredential struct {
	FamilyID       string
	CurrentDigest  []byte
	PreviousDigest []byte
	Version        int
	ExpiresAt      time.Time
	RotatedAt      time.Time
}

// SessionStore persists SessionFamily and RefreshCredential records.
type SessionStore interface {
	CreateFamily(ctx context.Context, family SessionFamily, refresh RefreshCredential) error
	GetFamily(ctx context.Context, id string) (SessionFamily, error)
	ListActiveFamiliesForOperator(ctx context.Context, operatorUserID string) ([]SessionFamily, error)
	RevokeFamily(ctx context.Context, id, reason string) error
	RevokeAllFamiliesForOperator(ctx context.Context, operatorUserID, reason string) error
	TouchFamily(ctx context.Context, id string, lastUsedAt time.Time) error

	GetRefresh(ctx context.Context, familyID string) (RefreshCredential, error)
	RotateRefresh(ctx context.Context, familyID string, newDigest []byte, expiresAt time.Time) error
}

// WebUILaunchGrant is a one-time, short-lived browser handoff. Raw grant
// material is never persisted; LookupID selects the row and Digest verifies it.
// The gateway binds the resulting bridge session to the interactive session
// family, so API tokens can never create a browser workspace.
type WebUILaunchGrant struct {
	ID             string
	LookupID       string
	Digest         []byte
	OperatorUserID string
	FamilyID       string
	CreatedAt      time.Time
	ExpiresAt      time.Time
	UsedAt         *time.Time
}

type WebUILaunchGrantStore interface {
	CreateWebUILaunchGrant(ctx context.Context, grant WebUILaunchGrant) error
	GetWebUILaunchGrantByLookupID(ctx context.Context, lookupID string) (WebUILaunchGrant, error)
	ConsumeWebUILaunchGrant(ctx context.Context, id string, usedAt time.Time) error
}

// WebUIBridgeSession is the opaque, durable browser session established after
// a launch grant is consumed. Only its digest is stored; the raw value lives
// solely in the HttpOnly gateway cookie.
type WebUIBridgeSession struct {
	ID, LookupID   string
	Digest         []byte
	OperatorUserID string
	FamilyID       string
	CreatedAt      time.Time
	ExpiresAt      time.Time
	RevokedAt      *time.Time
}

type WebUIBridgeSessionStore interface {
	CreateWebUIBridgeSession(context.Context, WebUIBridgeSession) error
	GetWebUIBridgeSessionByLookupID(context.Context, string) (WebUIBridgeSession, error)
	RevokeWebUIBridgeSession(context.Context, string, time.Time) error
}

// AuditActorType classifies who performed an audited action.
type AuditActorType string

const (
	AuditActorOperator  AuditActorType = "operator"
	AuditActorAPIToken  AuditActorType = "api_token"
	AuditActorSystem    AuditActorType = "system"
	AuditActorAnonymous AuditActorType = "anonymous"
)

// AuditOutcome is the result of the audited action.
type AuditOutcome string

const (
	AuditOutcomeSuccess AuditOutcome = "success"
	AuditOutcomeFailure AuditOutcome = "failure"
	AuditOutcomeDenied  AuditOutcome = "denied"
)

// AuditSeverity flags events that need elevated operator attention.
type AuditSeverity string

const (
	AuditSeverityInfo AuditSeverity = "info"
	AuditSeverityHigh AuditSeverity = "high"
)

// AuditEvent is one immutable, hash-chained audit record. Details must never
// contain passwords, raw tokens, authorization headers, or other secrets.
type AuditEvent struct {
	ID                  string
	Sequence            int64
	OccurredAt          time.Time
	ActorOperatorUserID string
	ActorType           AuditActorType
	AuthMethod          string
	CredentialID        string
	Action              string
	TargetType          string
	TargetID            string
	Outcome             AuditOutcome
	ReasonCode          string
	RequestID           string
	SourceAddr          string
	Severity            AuditSeverity
	Details             []byte // redacted JSON
}

// AuditFilter narrows AuditStore.List results.
type AuditFilter struct {
	ActorOperatorUserID string
	Action              string
	Since               time.Time
	BeforeSequence      int64 // when > 0, return events with sequence strictly less than this
	Limit               int
}

// AuditCheckpoint records a verified point in the audit hash chain.
type AuditCheckpoint struct {
	ID           string
	CreatedAt    time.Time
	LastSequence int64
	ChainHash    []byte
}

// AuditStore appends and lists AuditEvent records. Appends are hash-chained
// so tampering with a stored record is detectable, though not tamper-proof
// against host root access.
type AuditStore interface {
	Append(ctx context.Context, event AuditEvent) error
	List(ctx context.Context, filter AuditFilter) ([]AuditEvent, error)
	VerifyChain(ctx context.Context) error
	LatestSequence(ctx context.Context) (int64, []byte, error)
	CreateCheckpoint(ctx context.Context, checkpoint AuditCheckpoint) error
	LatestCheckpoint(ctx context.Context) (AuditCheckpoint, error)
	DeleteOlderThan(ctx context.Context, cutoff time.Time, maxSequence int64) (int64, error)
	ExportEvents(ctx context.Context, sinceSequence int64, limit int) ([]AuditEvent, error)
}

// ThrottleState is the durable per-account login-failure counter used to
// implement progressive delay and temporary lockout independent of process
// restarts.
type ThrottleState struct {
	Username       string
	FailureCount   int
	FirstFailureAt time.Time
	LastFailureAt  time.Time
	LockedUntil    time.Time
}

// ThrottleStore persists ThrottleState per username.
type ThrottleStore interface {
	Get(ctx context.Context, username string) (ThrottleState, error)
	RecordFailure(ctx context.Context, username string, now time.Time, windowReset time.Duration, lockDuration time.Duration, lockThreshold int) (ThrottleState, error)
	Reset(ctx context.Context, username string) error
}
