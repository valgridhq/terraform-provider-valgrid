package client

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// Namespace is a namespace of DNS configuration.
type Namespace struct {
	ID            string    `json:"namespace_id"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	ConfigVersion int64     `json:"config_version"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// NamespaceInput creates or updates a namespace. Nil fields are not sent.
type NamespaceInput struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
}

func (c *Client) CreateNamespace(ctx context.Context, in NamespaceInput) (*Namespace, error) {
	return create[Namespace](ctx, c, "namespaces", in)
}

func (c *Client) GetNamespace(ctx context.Context, id string) (*Namespace, error) {
	return get[Namespace](ctx, c, "namespaces", id)
}

func (c *Client) UpdateNamespace(ctx context.Context, id string, in NamespaceInput) (*Namespace, error) {
	return update[Namespace](ctx, c, "namespaces/"+url.PathEscape(id), in)
}

func (c *Client) DeleteNamespace(ctx context.Context, id string) error {
	return remove(ctx, c, "namespaces/"+url.PathEscape(id))
}

func (c *Client) ListNamespaces(ctx context.Context) ([]Namespace, error) {
	return listAll[Namespace](ctx, c, "namespaces", nil)
}

// Team is a team of users.
type Team struct {
	ID        string    `json:"team_id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TeamInput creates or updates a team. Nil fields are not sent; an empty
// email clears it.
type TeamInput struct {
	Name  *string `json:"name,omitempty"`
	Email *string `json:"email,omitempty"`
}

func (c *Client) CreateTeam(ctx context.Context, in TeamInput) (*Team, error) {
	return create[Team](ctx, c, "teams", in)
}

func (c *Client) GetTeam(ctx context.Context, id string) (*Team, error) {
	return get[Team](ctx, c, "teams", id)
}

func (c *Client) UpdateTeam(ctx context.Context, id string, in TeamInput) (*Team, error) {
	return update[Team](ctx, c, "teams/"+url.PathEscape(id), in)
}

func (c *Client) DeleteTeam(ctx context.Context, id string) error {
	return remove(ctx, c, "teams/"+url.PathEscape(id))
}

func (c *Client) ListTeams(ctx context.Context) ([]Team, error) {
	return listAll[Team](ctx, c, "teams", nil)
}

// User is a person in the tenant.
type User struct {
	ID        string    `json:"user_id"`
	TeamID    string    `json:"team_id"`
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	AvatarURL string    `json:"avatar_url"`
	UpdatedAt time.Time `json:"updated_at"`
}

// UserInput creates or updates a user. Nil fields are not sent.
type UserInput struct {
	FirstName *string `json:"first_name,omitempty"`
	LastName  *string `json:"last_name,omitempty"`
	Email     *string `json:"email,omitempty"`
	AvatarURL *string `json:"avatar_url,omitempty"`
	TeamID    *string `json:"team_id,omitempty"`
	Role      *string `json:"role,omitempty"`
}

func (c *Client) CreateUser(ctx context.Context, in UserInput) (*User, error) {
	return create[User](ctx, c, "users", in)
}

func (c *Client) GetUser(ctx context.Context, id string) (*User, error) {
	return get[User](ctx, c, "users", id)
}

func (c *Client) UpdateUser(ctx context.Context, id string, in UserInput) (*User, error) {
	return update[User](ctx, c, "users/"+url.PathEscape(id), in)
}

func (c *Client) DeleteUser(ctx context.Context, id string) error {
	return remove(ctx, c, "users/"+url.PathEscape(id))
}

func (c *Client) ListUsers(ctx context.Context) ([]User, error) {
	return listAll[User](ctx, c, "users", nil)
}

// SOA holds a zone's SOA record fields.
type SOA struct {
	PrimaryNS  string `json:"primary_ns"`
	Hostmaster string `json:"hostmaster"`
	Serial     int64  `json:"serial"`
	Refresh    int64  `json:"refresh"`
	Retry      int64  `json:"retry"`
	Expire     int64  `json:"expire"`
	Minimum    int64  `json:"minimum"`
	TTL        int64  `json:"ttl"`
}

// SOAInput sets SOA fields. Nil fields are not sent.
type SOAInput struct {
	PrimaryNS  *string `json:"primary_ns,omitempty"`
	Hostmaster *string `json:"hostmaster,omitempty"`
	Refresh    *int64  `json:"refresh,omitempty"`
	Retry      *int64  `json:"retry,omitempty"`
	Expire     *int64  `json:"expire,omitempty"`
	Minimum    *int64  `json:"minimum,omitempty"`
	TTL        *int64  `json:"ttl,omitempty"`
}

// Zone is a DNS zone in a namespace.
type Zone struct {
	ID          string    `json:"zone_id"`
	NamespaceID string    `json:"namespace_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	SOA         SOA       `json:"soa"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ZoneCreate creates a zone.
type ZoneCreate struct {
	NamespaceID string    `json:"namespace_id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	SOA         *SOAInput `json:"soa,omitempty"`
}

// ZoneUpdate updates a zone. Nil fields are not sent.
type ZoneUpdate struct {
	Description *string   `json:"description,omitempty"`
	SOA         *SOAInput `json:"soa,omitempty"`
}

func (c *Client) CreateZone(ctx context.Context, in ZoneCreate) (*Zone, error) {
	return create[Zone](ctx, c, "zones", in)
}

func (c *Client) GetZone(ctx context.Context, id string) (*Zone, error) {
	return get[Zone](ctx, c, "zones", id)
}

func (c *Client) UpdateZone(ctx context.Context, id string, in ZoneUpdate) (*Zone, error) {
	return update[Zone](ctx, c, "zones/"+url.PathEscape(id), in)
}

func (c *Client) DeleteZone(ctx context.Context, id string) error {
	return remove(ctx, c, "zones/"+url.PathEscape(id))
}

// ListZones lists the zones of a namespace, or of every namespace when
// namespaceID is empty, optionally only those with one of names.
func (c *Client) ListZones(ctx context.Context, namespaceID string, names ...string) ([]Zone, error) {
	query := url.Values{}
	if namespaceID != "" {
		query.Set("namespace_id", namespaceID)
	}
	for _, name := range names {
		query.Add("name", name)
	}
	return listAll[Zone](ctx, c, "zones", query)
}

// Record is one record of an RRSet.
type Record struct {
	Content  string `json:"content"`
	Disabled bool   `json:"disabled"`
}

// RRSet is the set of records with one name and type in a zone.
type RRSet struct {
	ID        string    `json:"rrset_id"`
	ZoneID    string    `json:"zone_id"`
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	TTL       int64     `json:"ttl"`
	Records   []Record  `json:"records"`
	UpdatedAt time.Time `json:"updated_at"`
}

// RRSetCreate creates an RRSet.
type RRSetCreate struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	TTL     int64    `json:"ttl"`
	Records []Record `json:"records"`
}

// RRSetUpdate updates an RRSet. Records, when set, replace all records.
type RRSetUpdate struct {
	TTL     *int64   `json:"ttl,omitempty"`
	Records []Record `json:"records,omitempty"`
}

func rrsetsPath(zoneID string) string {
	return "zones/" + url.PathEscape(zoneID) + "/rrsets"
}

func (c *Client) CreateRRSet(ctx context.Context, zoneID string, in RRSetCreate) (*RRSet, error) {
	return create[RRSet](ctx, c, rrsetsPath(zoneID), in)
}

func (c *Client) GetRRSet(ctx context.Context, zoneID, id string) (*RRSet, error) {
	return get[RRSet](ctx, c, rrsetsPath(zoneID), id)
}

func (c *Client) UpdateRRSet(ctx context.Context, zoneID, id string, in RRSetUpdate) (*RRSet, error) {
	return update[RRSet](ctx, c, rrsetsPath(zoneID)+"/"+url.PathEscape(id), in)
}

func (c *Client) DeleteRRSet(ctx context.Context, zoneID, id string) error {
	return remove(ctx, c, rrsetsPath(zoneID)+"/"+url.PathEscape(id))
}

// ListRRSets lists a zone's RRSets, optionally only those with the given
// name and type (empty means any).
func (c *Client) ListRRSets(ctx context.Context, zoneID, name, recordType string) ([]RRSet, error) {
	query := url.Values{}
	if name != "" {
		query.Set("name", name)
	}
	if recordType != "" {
		query.Set("type", recordType)
	}
	return listAll[RRSet](ctx, c, rrsetsPath(zoneID), query)
}

// Agent is a DNS agent registered for a namespace.
type Agent struct {
	ID            string     `json:"agent_id"`
	NamespaceID   string     `json:"namespace_id"`
	Name          string     `json:"name"`
	LastCheckedAt *time.Time `json:"last_checked_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	// Credential is returned only when the agent is registered.
	Credential string `json:"credential,omitempty"`
}

// AgentCreate registers an agent.
type AgentCreate struct {
	NamespaceID string `json:"namespace_id"`
	Name        string `json:"name"`
}

// AgentUpdate renames an agent.
type AgentUpdate struct {
	Name *string `json:"name,omitempty"`
}

func (c *Client) CreateAgent(ctx context.Context, in AgentCreate) (*Agent, error) {
	return create[Agent](ctx, c, "agents", in)
}

func (c *Client) GetAgent(ctx context.Context, id string) (*Agent, error) {
	return get[Agent](ctx, c, "agents", id)
}

func (c *Client) UpdateAgent(ctx context.Context, id string, in AgentUpdate) (*Agent, error) {
	return update[Agent](ctx, c, "agents/"+url.PathEscape(id), in)
}

func (c *Client) DeleteAgent(ctx context.Context, id string) error {
	return remove(ctx, c, "agents/"+url.PathEscape(id))
}

// Token is an API token.
type Token struct {
	ID          string     `json:"token_id"`
	UserID      string     `json:"user_id"`
	Description string     `json:"description"`
	Permissions []string   `json:"permissions"`
	ExpiresAt   time.Time  `json:"expires_at"`
	Revoked     bool       `json:"revoked"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	// Credential is returned only when the token is created.
	Credential string `json:"credential,omitempty"`
}

// TokenCreate creates an API token for the caller's user.
type TokenCreate struct {
	Description string     `json:"description,omitempty"`
	Permissions []string   `json:"permissions"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

// TokenUpdate changes a token's description.
type TokenUpdate struct {
	Description *string `json:"description,omitempty"`
}

func (c *Client) CreateToken(ctx context.Context, in TokenCreate) (*Token, error) {
	return create[Token](ctx, c, "tokens", in)
}

func (c *Client) GetToken(ctx context.Context, id string) (*Token, error) {
	return get[Token](ctx, c, "tokens", id)
}

func (c *Client) UpdateToken(ctx context.Context, id string, in TokenUpdate) (*Token, error) {
	return update[Token](ctx, c, "tokens/"+url.PathEscape(id), in)
}

func (c *Client) DeleteToken(ctx context.Context, id string) error {
	return remove(ctx, c, "tokens/"+url.PathEscape(id))
}

// AlertChannel is a place agent health alerts go: an email address, a
// Slack incoming webhook, a Microsoft Teams workflow webhook or a PagerDuty
// service. Webhook URLs and keys are never returned.
type AlertChannel struct {
	ID               string    `json:"alert_channel_id"`
	Kind             string    `json:"kind"`
	Name             string    `json:"name"`
	Email            string    `json:"email"`
	SlackWebhookHint string    `json:"slack_webhook_hint"`
	TeamsWebhookHint string    `json:"teams_webhook_hint"`
	PagerDutyKeyHint string    `json:"pagerduty_key_hint"`
	NamespaceIDs     []string  `json:"namespace_ids"`
	Enabled          bool      `json:"enabled"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// AlertChannelCreate creates an alert channel.
type AlertChannelCreate struct {
	Kind            string   `json:"kind"`
	Name            string   `json:"name"`
	Email           string   `json:"email,omitempty"`
	SlackWebhookURL string   `json:"slack_webhook_url,omitempty"`
	TeamsWebhookURL string   `json:"teams_webhook_url,omitempty"`
	PagerDutyKey    string   `json:"pagerduty_integration_key,omitempty"`
	NamespaceIDs    []string `json:"namespace_ids"`
	Enabled         bool     `json:"enabled"`
}

// AlertChannelUpdate changes an alert channel. Nil fields are not sent.
type AlertChannelUpdate struct {
	Name         *string   `json:"name,omitempty"`
	NamespaceIDs *[]string `json:"namespace_ids,omitempty"`
	Enabled      *bool     `json:"enabled,omitempty"`
}

func (c *Client) CreateAlertChannel(ctx context.Context, in AlertChannelCreate) (*AlertChannel, error) {
	return create[AlertChannel](ctx, c, "alert-channels", in)
}

func (c *Client) GetAlertChannel(ctx context.Context, id string) (*AlertChannel, error) {
	return get[AlertChannel](ctx, c, "alert-channels", id)
}

func (c *Client) UpdateAlertChannel(ctx context.Context, id string, in AlertChannelUpdate) (*AlertChannel, error) {
	return update[AlertChannel](ctx, c, "alert-channels/"+url.PathEscape(id), in)
}

func (c *Client) DeleteAlertChannel(ctx context.Context, id string) error {
	return remove(ctx, c, "alert-channels/"+url.PathEscape(id))
}

// Webhook is an endpoint that gets the organization's events as signed
// webhooks. Secret is returned only when it is created.
type Webhook struct {
	ID             string    `json:"webhook_id"`
	URL            string    `json:"url"`
	Description    string    `json:"description"`
	EventTypes     []string  `json:"event_types"`
	NamespaceIDs   []string  `json:"namespace_ids"`
	Enabled        bool      `json:"enabled"`
	DisabledReason string    `json:"disabled_reason"`
	Secret         string    `json:"secret"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// WebhookCreate creates a webhook endpoint.
type WebhookCreate struct {
	URL          string   `json:"url"`
	Description  string   `json:"description"`
	EventTypes   []string `json:"event_types"`
	NamespaceIDs []string `json:"namespace_ids"`
	Enabled      bool     `json:"enabled"`
}

// WebhookUpdate changes a webhook endpoint. Nil fields are not sent.
type WebhookUpdate struct {
	URL          *string   `json:"url,omitempty"`
	Description  *string   `json:"description,omitempty"`
	EventTypes   *[]string `json:"event_types,omitempty"`
	NamespaceIDs *[]string `json:"namespace_ids,omitempty"`
	Enabled      *bool     `json:"enabled,omitempty"`
}

func (c *Client) CreateWebhook(ctx context.Context, in WebhookCreate) (*Webhook, error) {
	return create[Webhook](ctx, c, "webhooks", in)
}

func (c *Client) GetWebhook(ctx context.Context, id string) (*Webhook, error) {
	return get[Webhook](ctx, c, "webhooks", id)
}

func (c *Client) UpdateWebhook(ctx context.Context, id string, in WebhookUpdate) (*Webhook, error) {
	return update[Webhook](ctx, c, "webhooks/"+url.PathEscape(id), in)
}

func (c *Client) DeleteWebhook(ctx context.Context, id string) error {
	return remove(ctx, c, "webhooks/"+url.PathEscape(id))
}

func create[T any](ctx context.Context, c *Client, path string, in any) (*T, error) {
	var out T
	if _, err := c.do(ctx, http.MethodPost, path, nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func get[T any](ctx context.Context, c *Client, collection, id string) (*T, error) {
	var out T
	if _, err := c.do(ctx, http.MethodGet, collection+"/"+url.PathEscape(id), nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func update[T any](ctx context.Context, c *Client, path string, in any) (*T, error) {
	var out T
	if _, err := c.do(ctx, http.MethodPatch, path, nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// remove deletes the object at path. An object that is already gone is not
// an error.
func remove(ctx context.Context, c *Client, path string) error {
	_, err := c.do(ctx, http.MethodDelete, path, nil, nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// Check is a name that agents look up, and connect to, from inside the
// customer's network. Port is 0 for a dns check.
type Check struct {
	ID              string        `json:"check_id"`
	NamespaceID     string        `json:"namespace_id"`
	Name            string        `json:"name"`
	Hostname        string        `json:"hostname"`
	Kind            string        `json:"kind"`
	Port            int64         `json:"port"`
	Path            string        `json:"path"`
	SkipTLSVerify   bool          `json:"skip_tls_verify"`
	IntervalSeconds int64         `json:"interval_seconds"`
	AgentIDs        []string      `json:"agent_ids"`
	Enabled         bool          `json:"enabled"`
	Failover        CheckFailover `json:"failover"`
}

// CheckFailover is what a check changes in the DNS answer of its name while
// addresses of it fail. Mode is off, leave_out or backup.
type CheckFailover struct {
	Mode          string `json:"mode"`
	BackupAddress string `json:"backup_address,omitempty"`
	SwitchBack    string `json:"switch_back,omitempty"`
}

// CheckInput creates or updates a check. Nil fields are not sent. The
// namespace can only be set on create.
type CheckInput struct {
	NamespaceID     *string        `json:"namespace_id,omitempty"`
	Name            *string        `json:"name,omitempty"`
	Hostname        *string        `json:"hostname,omitempty"`
	Kind            *string        `json:"kind,omitempty"`
	Port            *int64         `json:"port,omitempty"`
	Path            *string        `json:"path,omitempty"`
	SkipTLSVerify   *bool          `json:"skip_tls_verify,omitempty"`
	IntervalSeconds *int64         `json:"interval_seconds,omitempty"`
	AgentIDs        *[]string      `json:"agent_ids,omitempty"`
	Enabled         *bool          `json:"enabled,omitempty"`
	Failover        *CheckFailover `json:"failover,omitempty"`
}

func (c *Client) CreateCheck(ctx context.Context, in CheckInput) (*Check, error) {
	return create[Check](ctx, c, "checks", in)
}

func (c *Client) GetCheck(ctx context.Context, id string) (*Check, error) {
	return get[Check](ctx, c, "checks", id)
}

func (c *Client) UpdateCheck(ctx context.Context, id string, in CheckInput) (*Check, error) {
	return update[Check](ctx, c, "checks/"+url.PathEscape(id), in)
}

func (c *Client) DeleteCheck(ctx context.Context, id string) error {
	return remove(ctx, c, "checks/"+url.PathEscape(id))
}
