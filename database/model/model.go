// Package model defines the database models and data structures used by the Space UI panel.
package model

import (
	"fmt"

	"github.com/disp911/space-ui/v3/util/json_util"
	"github.com/disp911/space-ui/v3/xray"
)

// Protocol represents the protocol type for Xray inbounds.
type Protocol string

// Protocol constants for different Xray inbound protocols
const (
	VMESS       Protocol = "vmess"
	VLESS       Protocol = "vless"
	Tunnel      Protocol = "tunnel"
	HTTP        Protocol = "http"
	Trojan      Protocol = "trojan"
	Shadowsocks Protocol = "shadowsocks"
	Mixed       Protocol = "mixed"
	WireGuard   Protocol = "wireguard"
	// UI stores Hysteria v1 and v2 both as "hysteria" and uses
	// settings.version to discriminate. Imports from outside the panel
	// can carry the literal "hysteria2" string, so IsHysteria below
	// accepts both.
	Hysteria  Protocol = "hysteria"
	Hysteria2 Protocol = "hysteria2"
	// MTProto inbounds are served by the bundled telemt proxy for Telegram,
	// not by Xray; every Xray API call and config build must skip them.
	MTProto Protocol = "mtproto"
)

// IsXrayProtocol reports whether inbounds of protocol p run inside Xray.
func IsXrayProtocol(p Protocol) bool {
	return p != MTProto
}

// IsHysteria returns true for both "hysteria" and "hysteria2".
// Use instead of a bare ==model.Hysteria check: a v2 inbound stored
// with the literal v2 string would otherwise fall through (#4081).
func IsHysteria(p Protocol) bool {
	return p == Hysteria || p == Hysteria2
}

// User represents a user account in the Space UI panel.
type User struct {
	Id       int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// Session is a login to the panel. The browser holds a random token; the
// panel keeps only its SHA-256, so a copy of the database opens no session.
type Session struct {
	TokenHash string `gorm:"primaryKey"`
	UserId    int    `gorm:"index;not null"`
	Expires   int64  `gorm:"index;not null"` // Unix seconds
}

// Inbound represents an Xray inbound configuration with traffic statistics and settings.
type Inbound struct {
	Id                   int                  `json:"id" form:"id" gorm:"primaryKey;autoIncrement"`                                                    // Unique identifier
	UserId               int                  `json:"-"`                                                                                               // Associated user ID
	Up                   int64                `json:"up" form:"up"`                                                                                    // Upload traffic in bytes
	Down                 int64                `json:"down" form:"down"`                                                                                // Download traffic in bytes
	Total                int64                `json:"total" form:"total"`                                                                              // Total traffic limit in bytes
	AllTime              int64                `json:"allTime" form:"allTime" gorm:"default:0"`                                                         // All-time traffic usage
	Remark               string               `json:"remark" form:"remark"`                                                                            // Human-readable remark
	Enable               bool                 `json:"enable" form:"enable" gorm:"index:idx_enable_traffic_reset,priority:1"`                           // Whether the inbound is enabled
	ExpiryTime           int64                `json:"expiryTime" form:"expiryTime"`                                                                    // Expiration timestamp
	TrafficReset         string               `json:"trafficReset" form:"trafficReset" gorm:"default:never;index:idx_enable_traffic_reset,priority:2"` // Traffic reset schedule
	LastTrafficResetTime int64                `json:"lastTrafficResetTime" form:"lastTrafficResetTime" gorm:"default:0"`                               // Last traffic reset timestamp
	ClientStats          []xray.ClientTraffic `gorm:"foreignKey:InboundId;references:Id" json:"clientStats" form:"clientStats"`                        // Client traffic statistics

	// Xray configuration fields
	Listen         string   `json:"listen" form:"listen"`
	Port           int      `json:"port" form:"port"`
	Protocol       Protocol `json:"protocol" form:"protocol"`
	Settings       string   `json:"settings" form:"settings"`
	StreamSettings string   `json:"streamSettings" form:"streamSettings"`
	Tag            string   `json:"tag" form:"tag" gorm:"unique"`
	Sniffing       string   `json:"sniffing" form:"sniffing"`
}

// OutboundTraffics tracks traffic statistics for Xray outbound connections.
type OutboundTraffics struct {
	Id    int    `json:"id" form:"id" gorm:"primaryKey;autoIncrement"`
	Tag   string `json:"tag" form:"tag" gorm:"unique"`
	Up    int64  `json:"up" form:"up" gorm:"default:0"`
	Down  int64  `json:"down" form:"down" gorm:"default:0"`
	Total int64  `json:"total" form:"total" gorm:"default:0"`
}

// InboundClientIps stores IP addresses associated with inbound clients for access control.
type InboundClientIps struct {
	Id          int    `json:"id" gorm:"primaryKey;autoIncrement"`
	ClientEmail string `json:"clientEmail" form:"clientEmail" gorm:"unique"`
	Ips         string `json:"ips" form:"ips"`
}

// HistoryOfSeeders tracks which database seeders have been executed to prevent re-running.
type HistoryOfSeeders struct {
	Id         int    `json:"id" gorm:"primaryKey;autoIncrement"`
	SeederName string `json:"seederName"`
}

// GenXrayInboundConfig generates an Xray inbound configuration from the Inbound model.
func (i *Inbound) GenXrayInboundConfig() *xray.InboundConfig {
	listen := i.Listen
	// Default to 0.0.0.0 (all interfaces) when listen is empty
	// This ensures proper dual-stack IPv4/IPv6 binding in systems where bindv6only=0
	if listen == "" {
		listen = "0.0.0.0"
	}
	listen = fmt.Sprintf("\"%v\"", listen)
	return &xray.InboundConfig{
		Listen:         json_util.RawMessage(listen),
		Port:           i.Port,
		Protocol:       string(i.Protocol),
		Settings:       json_util.RawMessage(i.Settings),
		StreamSettings: json_util.RawMessage(i.StreamSettings),
		Tag:            i.Tag,
		Sniffing:       json_util.RawMessage(i.Sniffing),
	}
}

// Setting stores key-value configuration settings for the Space UI panel.
type Setting struct {
	Id    int    `json:"id" form:"id" gorm:"primaryKey;autoIncrement"`
	Key   string `json:"key" form:"key"`
	Value string `json:"value" form:"value"`
}

type CustomGeoResource struct {
	Id            int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Type          string `json:"type" gorm:"not null;uniqueIndex:idx_custom_geo_type_alias;column:geo_type"`
	Alias         string `json:"alias" gorm:"not null;uniqueIndex:idx_custom_geo_type_alias"`
	Url           string `json:"url" gorm:"not null"`
	LocalPath     string `json:"localPath" gorm:"column:local_path"`
	LastUpdatedAt int64  `json:"lastUpdatedAt" gorm:"default:0;column:last_updated_at"`
	LastModified  string `json:"lastModified" gorm:"column:last_modified"`
	CreatedAt     int64  `json:"createdAt" gorm:"autoCreateTime;column:created_at"`
	UpdatedAt     int64  `json:"updatedAt" gorm:"autoUpdateTime;column:updated_at"`
}

// RuleList is a list of domains or of subnets the panel hands out as a
// sing-box rule-set (.srs), for a router running sing-box to fetch as a
// remote rule-set.
type RuleList struct {
	Id   int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Name string `json:"name" gorm:"not null;uniqueIndex"`
	// Kind is "domains" or "subnets"; a list keeps the kind it was made with.
	Kind string `json:"kind" gorm:"not null"`
	// Sections are the list's parts, e.g. one a service, in their order.
	Sections []RuleListSection `json:"sections" gorm:"type:text;serializer:json;not null;default:'[]'"`
	// Count is how many entries the rule-set holds: those of the enabled
	// sections, each once.
	Count     int    `json:"count" gorm:"not null;default:0"`
	Srs       []byte `json:"-"`
	CreatedAt int64  `json:"createdAt" gorm:"autoCreateTime:milli"`
	UpdatedAt int64  `json:"updatedAt" gorm:"autoUpdateTime:milli"`
}

// RuleListSection is a named part of a list, e.g. a service's domains, that
// can be switched off without losing its entries.
type RuleListSection struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	// Entries are the section's lines as the panel normalized them, one a line.
	Entries string `json:"entries"`
	Count   int    `json:"count"`
	// Network and Ports keep a subnets section to connections of one network
	// ("tcp" or "udp") and to some ports, each a port ("3478") or a range
	// ("19000-20000"), e.g. a service's voice calls; none mean every one.
	Network string   `json:"network,omitempty"`
	Ports   []string `json:"ports,omitempty"`
}

type ClientReverse struct {
	Tag string `json:"tag"`
}

// Client represents a client configuration for Xray inbounds with traffic limits and settings.
type Client struct {
	ID         string         `json:"id,omitempty"`                 // Unique client identifier
	Security   string         `json:"security"`                     // Security method (e.g., "auto", "aes-128-gcm")
	Password   string         `json:"password,omitempty"`           // Client password
	Flow       string         `json:"flow,omitempty"`               // Flow control (XTLS)
	Reverse    *ClientReverse `json:"reverse,omitempty"`            // VLESS simple reverse proxy settings
	Auth       string         `json:"auth,omitempty"`               // Auth password (Hysteria)
	Email      string         `json:"email"`                        // Client email identifier
	LimitIP    int            `json:"limitIp"`                      // IP limit for this client
	RateUp     int            `json:"rateUp,omitempty"`             // MTProto upload limit in Mbit/s; 0 is unlimited
	RateDown   int            `json:"rateDown,omitempty"`           // MTProto download limit in Mbit/s; 0 is unlimited
	MaxConns   int            `json:"maxConns,omitempty"`           // MTProto concurrent connection limit; 0 is unlimited
	SourceDeny []string       `json:"sourceDeny,omitempty"`         // MTProto addresses or networks the client is refused from
	TotalGB    int64          `json:"totalGB" form:"totalGB"`       // Total traffic limit in GB
	ExpiryTime int64          `json:"expiryTime" form:"expiryTime"` // Expiration timestamp
	Enable     bool           `json:"enable" form:"enable"`         // Whether the client is enabled
	SubID      string         `json:"subId" form:"subId"`           // Subscription identifier
	Comment    string         `json:"comment" form:"comment"`       // Client comment
	Reset      int            `json:"reset" form:"reset"`           // Reset period in days
	CreatedAt  int64          `json:"created_at,omitempty"`         // Creation timestamp
	UpdatedAt  int64          `json:"updated_at,omitempty"`         // Last update timestamp
}

// XrayLogEntry is one parsed line of Xray's access log. These rows live in
// their own database (see database.GetLogDB) rather than in space-ui.db: they are
// high-volume, disposable operational data, and keeping them out of the panel
// database keeps backups small and log writes off the configuration database.
type XrayLogEntry struct {
	Id          int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	Day         string `json:"day" gorm:"size:10;not null;index:idx_xray_log_day_ts,priority:1"`
	Timestamp   int64  `json:"timestamp" gorm:"not null;index:idx_xray_log_day_ts,priority:2;uniqueIndex:idx_xray_log_dedupe,priority:1"`
	FromAddress string `json:"fromAddress" gorm:"uniqueIndex:idx_xray_log_dedupe,priority:2"`
	ToAddress   string `json:"toAddress" gorm:"uniqueIndex:idx_xray_log_dedupe,priority:3"`
	Inbound     string `json:"inbound"`
	Outbound    string `json:"outbound" gorm:"index"`
	Email       string `json:"email" gorm:"index"`
}
