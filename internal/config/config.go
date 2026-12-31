// Package config holds the personal settings of a user: ChurchTools login and
// the last chosen campus. The file lives in the user profile, not in the
// shared working directory, because its secrets are encrypted for one PC.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	_ "time/tzdata" // time zones also on Windows without a zoneinfo database

	"github.com/janmz/churchtools-utilities/ctconfig"
)

// DefaultTimezone is used when timezone is not set.
const DefaultTimezone = "Europe/Berlin"

// Config is stored with github.com/janmz/sconfig: a plaintext value in
// "login_token" or "password" is encrypted (machine-bound) on the first load.
type Config struct {
	BaseURL                  string `json:"base_url"`
	MainURL                  string `json:"main_url,omitempty"`
	LoginTokenPassword       string `json:"login_token,omitempty"`
	LoginTokenSecurePassword string `json:"login_token_secure,omitempty"`
	Username                 string `json:"username,omitempty"`
	Password                 string `json:"password,omitempty"`
	SecurePassword           string `json:"secure_password,omitempty"`
	Timezone                 string `json:"timezone,omitempty"`
	// CampusID is the campus chosen last, used when the person has none.
	CampusID int `json:"campus_id,omitempty"`
	// OutputDir receives an additional copy of every new presentation. It is
	// personal, because paths differ between PCs. Nothing is deleted there.
	OutputDir string `json:"output_dir,omitempty"`
	// TrustedHosts are computers in the network from which a template named in
	// the shared settings may be opened. Opening sends them the Windows login.
	TrustedHosts []string `json:"trusted_hosts,omitempty"`
	// Port of the local web interface, 0 = DefaultPort.
	Port int `json:"port,omitempty"`
	// ComfyURL is the ComfyUI that creates the pictures of sermons on this
	// computer, "" = comfy.DefaultURL.
	ComfyURL string `json:"comfyui_url,omitempty"`
}

// JSON keys of values that are changed one by one.
const (
	KeyCampusID  = "campus_id"
	KeyOutputDir = "output_dir"
	KeyPort      = "port"
	KeyTrusted   = "trusted_hosts"
	KeyComfyURL  = "comfyui_url"
)

// DefaultPort of the local web interface.
const DefaultPort = 8790

// ValidatePort checks a port for the web interface.
func ValidatePort(port int) error { return ctconfig.ValidateRange("port", port, 1024, 65535) }

// DefaultPath returns the config file in the user profile.
func DefaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ctconfig.DefaultConfigName
	}
	return filepath.Join(dir, "churchtools-slides", ctconfig.DefaultConfigName)
}

// Location returns the configured time zone.
func (c Config) Location() (*time.Location, error) {
	name := strings.TrimSpace(c.Timezone)
	if name == "" {
		name = DefaultTimezone
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("timezone %q unbekannt: %w", name, err)
	}
	return loc, nil
}

// UseLoginToken switches the login to token and removes stored passwords.
func (c *Config) UseLoginToken(token string) {
	c.LoginTokenPassword, c.LoginTokenSecurePassword = strings.TrimSpace(token), ""
	c.Username, c.Password, c.SecurePassword = "", "", ""
}

// UsePassword switches the login to username/password and removes a stored
// login token. The password is kept verbatim.
func (c *Config) UsePassword(username, password string) {
	c.Username, c.Password, c.SecurePassword = strings.TrimSpace(username), password, ""
	c.LoginTokenPassword, c.LoginTokenSecurePassword = "", ""
}

// Load reads the file, applies CT_* environment overrides and validates.
func Load(path string) (Config, error) {
	cfg, err := LoadFile(path)
	if err != nil {
		return cfg, err
	}
	ctconfig.ApplyConnectionEnv(&cfg.BaseURL, &cfg.MainURL, &cfg.LoginTokenPassword, &cfg.Username, &cfg.Password)
	ctconfig.ApplyEnv(&cfg.Timezone, "CT_TIMEZONE")
	return cfg, cfg.Validate()
}

// LoadFile reads only the file (no environment, no validation). Use it
// before saving, so environment values never end up on disk.
func LoadFile(path string) (Config, error) {
	var cfg Config
	if err := ctconfig.CheckSize(path); err != nil {
		return cfg, err
	}
	err := ctconfig.LoadSecure(&cfg, path)
	return cfg, err
}

// Save writes the configuration with encrypted secrets (owner-only file).
func Save(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return ctconfig.SaveSecure(&cfg, path)
}

// Exists reports whether a config file exists at path.
func Exists(path string) bool { return ctconfig.Exists(path) }

// Validate normalises the URLs and checks credentials and time zone.
func (c *Config) Validate() error {
	conn := ctconfig.Connection{
		BaseURL: c.BaseURL, MainURL: c.MainURL,
		LoginToken: c.LoginTokenPassword, Username: c.Username, Password: c.Password,
	}
	err := conn.Validate()
	c.BaseURL, c.MainURL = conn.BaseURL, conn.MainURL
	if err != nil {
		return err
	}
	_, err = c.Location()
	return err
}
