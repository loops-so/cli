package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/zalando/go-keyring"
)

const (
	DefaultEndpointURL = "https://app.loops.so/api/v1"
	keyringService     = "loops"
)

type Config struct {
	APIKey      string
	EndpointURL string
	Debug       bool
}

func EndpointURL(team string) (string, error) {
	pc, err := LoadPersistentConfig()
	if err != nil {
		return "", err
	}
	return endpointURL(team, pc), nil
}

func endpointURL(team string, pc *PersistentConfig) string {
	if v := normalizeEndpointURL(os.Getenv("LOOPS_ENDPOINT_URL")); v != "" {
		return v
	}
	if pc != nil {
		if v := normalizeEndpointURL(pc.EndpointOverrides[team]); v != "" {
			return v
		}
	}
	return DefaultEndpointURL
}

func normalizeEndpointURL(endpoint string) string {
	endpoint = strings.TrimSpace(endpoint)
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return endpoint
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawPath = strings.TrimRight(parsed.RawPath, "/")
	return parsed.String()
}

func Load(teamOverride string) (*Config, error) {
	if v := os.Getenv("LOOPS_API_KEY"); v != "" {
		return &Config{APIKey: v, EndpointURL: endpointURL("", nil)}, nil
	}

	pc, err := LoadPersistentConfig()
	if err != nil {
		return nil, err
	}

	team := teamOverride
	if team == "" {
		team = pc.ActiveTeam

		// if there is only one key, use it even if its not active
		if team == "" && len(pc.Teams) == 1 {
			team = pc.Teams[0]
		}
	}

	cfg := &Config{
		EndpointURL: endpointURL(team, pc),
	}
	if team != "" {
		key, err := keyring.Get(keyringService, "key:"+team)
		if err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return nil, fmt.Errorf("could not read keyring: %w", err)
		}
		cfg.APIKey = key
	}

	if cfg.APIKey == "" {
		return nil, errors.New("no active team set — run `loops auth login <name>` to authenticate")
	}

	return cfg, nil
}
