package models

import (
	"math"
	"strconv"
	"strings"
)

// ProviderExample represents an example option value for a provider configuration field.
type ProviderExample struct {
	Value    string `json:"Value"`
	Help     string `json:"Help,omitempty"`
	Provider string `json:"Provider,omitempty"`
}

// ProviderOption represents a configurable field on an Rclone storage provider.
type ProviderOption struct {
	Name       string            `json:"Name"`
	Help       string            `json:"Help"`
	Provider   string            `json:"Provider,omitempty"`
	Hide       int               `json:"Hide,omitempty"`
	Type       string            `json:"Type"`
	Default    interface{}       `json:"Default,omitempty"`
	DefaultStr string            `json:"DefaultStr,omitempty"`
	Required   bool              `json:"Required"`
	IsPassword bool              `json:"IsPassword"`
	Sensitive  bool              `json:"Sensitive"`
	Advanced   bool              `json:"Advanced"`
	Exclusive  bool              `json:"Exclusive"`
	Examples   []ProviderExample `json:"Examples,omitempty"`
}

// IsHiddenInConfig returns true if the option should be hidden from configuration wizards.
func (o ProviderOption) IsHiddenInConfig() bool {
	return (o.Hide & 2) != 0
}

// Provider represents an Rclone backend storage provider definition.
type Provider struct {
	Name        string           `json:"Name"`
	Description string           `json:"Description"`
	Prefix      string           `json:"Prefix,omitempty"`
	Hide        bool             `json:"Hide"`
	Options     []ProviderOption `json:"Options"`
}

// ProvidersResponse represents the response payload from Rclone RC /config/providers.
type ProvidersResponse struct {
	Providers []Provider `json:"providers"`
}

// CreateRemoteRequest defines the payload for creating a remote via /config/create.
type CreateRemoteRequest struct {
	Name       string                 `json:"name"`
	Type       string                 `json:"type"`
	Parameters map[string]interface{} `json:"parameters"`
	Opt        map[string]interface{} `json:"opt,omitempty"`
}

// DeleteRemoteRequest defines the payload for removing a remote via /config/delete.
type DeleteRemoteRequest struct {
	Name string `json:"name"`
}

// ProviderCategory represents a grouping of storage providers.
type ProviderCategory string

const (
	CategoryCloud    ProviderCategory = "cloud"
	CategoryObject   ProviderCategory = "object"
	CategoryProtocol ProviderCategory = "protocol"
	CategoryVirtual  ProviderCategory = "virtual"
	CategoryOther    ProviderCategory = "other"
)

// ProviderCatalogItem represents an enriched provider metadata entry.
type ProviderCatalogItem struct {
	Name          string           `json:"name"`
	Description   string           `json:"description"`
	Prefix        string           `json:"prefix,omitempty"`
	Category      ProviderCategory `json:"category"`
	Popular       bool             `json:"popular"`
	SupportsOAuth bool             `json:"supports_oauth"`
	Options       []ProviderOption `json:"options,omitempty"`
}

// OAuthCapableProviders lists cloud providers that use OAuth 2.0 authorization flows.
var OAuthCapableProviders = map[string]bool{
	"drive":         true,
	"onedrive":      true,
	"dropbox":       true,
	"box":           true,
	"pcloud":        true,
	"hubic":         true,
	"yandex":        true,
	"mailru":        true,
	"google photos": true,
	"zoho":          true,
}

// ProviderLabels maps rclone provider type identifiers to user-friendly display labels.
var ProviderLabels = map[string]string{
	"drive":                "Google Drive",
	"onedrive":             "Microsoft OneDrive",
	"dropbox":              "Dropbox",
	"s3":                   "Amazon S3",
	"b2":                   "Backblaze B2",
	"box":                  "Box",
	"pcloud":               "pCloud",
	"mega":                 "Mega",
	"sftp":                 "SFTP",
	"smb":                  "SMB / CIFS",
	"webdav":               "WebDAV",
	"azureblob":            "Azure Blob Storage",
	"google cloud storage": "Google Cloud Storage",
}

// IsOAuthProvider returns true if the remote provider type uses OAuth authentication.
func IsOAuthProvider(providerType string) bool {
	return OAuthCapableProviders[strings.ToLower(strings.TrimSpace(providerType))]
}

// ProviderCatalogResponse represents categorized providers for the UI wizard and MCP tools.
type ProviderCatalogResponse struct {
	Providers  []ProviderCatalogItem `json:"providers"`
	Categories []ProviderCategory    `json:"categories"`
}

// CreateRemoteBridgeRequest defines the payload for creating a remote with an optional profile bridge and crypt overlay.
type CreateRemoteBridgeRequest struct {
	Name                    string                 `json:"name"`
	Type                    string                 `json:"type"`
	Parameters              map[string]interface{} `json:"parameters"`
	Opt                     map[string]interface{} `json:"opt,omitempty"`
	CreateProfile           bool                   `json:"create_profile,omitempty"`
	LocalPath               string                 `json:"local_path,omitempty"`
	RemoteSubpath           string                 `json:"remote_subpath,omitempty"`
	ProfileName             string                 `json:"profile_name,omitempty"`
	Schedule                string                 `json:"schedule,omitempty"`
	EncryptRemote           bool                   `json:"encrypt_remote,omitempty"`
	CryptPassword           string                 `json:"crypt_password,omitempty"`
	CryptPassword2          string                 `json:"crypt_password2,omitempty"`
	CryptFilenameEncryption string                 `json:"crypt_filename_encryption,omitempty"`
	AccelerateHasher        bool                   `json:"accelerate_hasher,omitempty"`
	HasherHashes            []string               `json:"hasher_hashes,omitempty"`
}

// ConfigOptionExample describes a single selectable choice in a multi-step Rclone RC config prompt.
type ConfigOptionExample struct {
	Value string `json:"value"`
	Help  string `json:"help,omitempty"`
}

// ConfigOption captures the structured prompt returned by Rclone RC /config/create or /config/update
// when State is non-empty (e.g., OneDrive choose_type_done / choose_drive / drive_ok or Google Drive Shared Drive).
type ConfigOption struct {
	Name       string                `json:"name,omitempty"`
	Help       string                `json:"help,omitempty"`
	Type       string                `json:"type,omitempty"`
	Default    string                `json:"default,omitempty"`
	Required   bool                  `json:"required,omitempty"`
	IsPassword bool                  `json:"is_password,omitempty"`
	Exclusive  bool                  `json:"exclusive,omitempty"`
	Examples   []ConfigOptionExample `json:"examples,omitempty"`
}

// ParseConfigOption converts a raw Rclone RC Option map into a typed ConfigOption.
func ParseConfigOption(raw map[string]any) *ConfigOption {
	if len(raw) == 0 {
		return nil
	}
	opt := &ConfigOption{}
	if v, ok := raw["Name"].(string); ok {
		opt.Name = strings.TrimSpace(v)
	}
	if v, ok := raw["Help"].(string); ok {
		opt.Help = strings.TrimSpace(v)
	}
	if v, ok := raw["Type"].(string); ok {
		opt.Type = strings.TrimSpace(v)
	}
	if v, ok := raw["Required"].(bool); ok {
		opt.Required = v
	}
	if v, ok := raw["IsPassword"].(bool); ok {
		opt.IsPassword = v
	}
	if v, ok := raw["Exclusive"].(bool); ok {
		opt.Exclusive = v
	}
	if v, ok := raw["Default"]; ok && v != nil {
		switch tv := v.(type) {
		case string:
			opt.Default = tv
		case bool:
			if tv {
				opt.Default = "true"
			} else {
				opt.Default = "false"
			}
		case float64:
			if tv == math.Trunc(tv) {
				opt.Default = strconv.FormatInt(int64(tv), 10)
			} else {
				opt.Default = strconv.FormatFloat(tv, 'f', -1, 64)
			}
		}
	}
	if exRaw, ok := raw["Examples"].([]any); ok && len(exRaw) > 0 {
		examples := make([]ConfigOptionExample, 0, len(exRaw))
		for _, item := range exRaw {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			ex := ConfigOptionExample{}
			if v, ok := m["Value"].(string); ok {
				ex.Value = v
			}
			if h, ok := m["Help"].(string); ok {
				ex.Help = strings.TrimSpace(h)
			}
			examples = append(examples, ex)
		}
		if len(examples) > 0 {
			opt.Examples = examples
		}
	}
	return opt
}

// CreateRemoteResult represents the response after creating a remote (and optional profile).
type CreateRemoteResult struct {
	RemoteName   string        `json:"remote_name"`
	RemoteType   string        `json:"remote_type"`
	ProfileID    string        `json:"profile_id,omitempty"`
	ProfileName  string        `json:"profile_name,omitempty"`
	NeedsAuth    bool          `json:"needs_auth,omitempty"`
	AuthURL      string        `json:"auth_url,omitempty"`
	ConfigState  string        `json:"config_state,omitempty"`
	ConfigOption *ConfigOption `json:"config_option,omitempty"`
	NextStep     string        `json:"next_step,omitempty"`
	Status       string        `json:"status,omitempty"`
	Success      bool          `json:"success"`
	Message      string        `json:"message"`
}

// SubmitRemoteTokenRequest defines the payload for pasting an OAuth token JSON into a remote.
type SubmitRemoteTokenRequest struct {
	Token string `json:"token"`
}

// ContinueRemoteConfigRequest defines the payload for advancing a multi-step Rclone RC config prompt.
type ContinueRemoteConfigRequest struct {
	State  string `json:"state"`
	Result string `json:"result"`
}
