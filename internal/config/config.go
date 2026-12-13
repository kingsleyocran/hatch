package config

import (
	"os"
	"path/filepath"
	"runtime"

	"gopkg.in/yaml.v3"
)

type Config struct {
	DefaultTLD string `yaml:"default_tld"`
	AutoHTTPS  bool   `yaml:"auto_https"`
	DaemonPort int    `yaml:"daemon_port"`
	HTTPSPort  int    `yaml:"https_port"`
	DNSPort    int    `yaml:"dns_port"`
	LogLevel   string `yaml:"log_level"`
	LogFile    string `yaml:"log_file"`
}

func Default() *Config {
	return &Config{
		DefaultTLD: "test",
		AutoHTTPS:  true,
		DaemonPort: 80,
		HTTPSPort:  443,
		DNSPort:    15353,
		LogLevel:   "info",
		LogFile:    filepath.Join(Dir(), "hatch.log"),
	}
}

func (c *Config) CertsDir() string {
	return filepath.Join(Dir(), "certs")
}

func Dir() string {
	if v := os.Getenv("HATCH_DIR"); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".hatch")
}

func DefaultPath() string {
	return filepath.Join(Dir(), "config.yaml")
}

// SetupMarkerPath is a file written when `hatch setup` completes. It is the
// cross-platform signal that setup has run (used directly on Windows, where
// there is no resolver file to probe).
func SetupMarkerPath() string {
	return filepath.Join(Dir(), ".setup-done")
}

// MarkSetupComplete records that setup finished successfully.
func MarkSetupComplete() error {
	if err := os.MkdirAll(Dir(), 0755); err != nil {
		return err
	}
	return os.WriteFile(SetupMarkerPath(), []byte("ok\n"), 0644)
}

func (c *Config) SocketPath() string {
	if runtime.GOOS == "windows" {
		return "127.0.0.1:19876"
	}
	return filepath.Join(Dir(), "hatch.sock")
}

func IsWindows() bool {
	return runtime.GOOS == "windows"
}

func Load(path string) (*Config, error) {
	cfg := Default()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, err
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

func Save(cfg *Config, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}
