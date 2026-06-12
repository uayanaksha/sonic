// Package config loads the sonic server configuration from environment
// variables, applying sensible defaults for a containerized deployment.
package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds the runtime configuration for the `serve` command.
type Config struct {
	MusicDir    string // SONIC_MUSIC_DIR    (default /music)
	ListenAddr  string // SONIC_LISTEN_ADDR  (default :8080)
	IcecastHost string // SONIC_ICECAST_HOST (default 127.0.0.1)
	IcecastPort int    // SONIC_ICECAST_PORT (default 8000)
}

// Load reads configuration from the environment and validates it.
func Load() (Config, error) {
	c := Config{
		MusicDir:    Getenv("SONIC_MUSIC_DIR", "/music"),
		ListenAddr:  Getenv("SONIC_LISTEN_ADDR", ":8080"),
		IcecastHost: Getenv("SONIC_ICECAST_HOST", "127.0.0.1"),
		IcecastPort: 8000,
	}
	if v := os.Getenv("SONIC_ICECAST_PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p <= 0 || p > 65535 {
			return Config{}, fmt.Errorf("invalid SONIC_ICECAST_PORT %q", v)
		}
		c.IcecastPort = p
	}
	if c.MusicDir == "" {
		return Config{}, fmt.Errorf("SONIC_MUSIC_DIR must not be empty")
	}
	return c, nil
}

// Getenv returns the value of key, or def when the variable is unset/empty.
func Getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
