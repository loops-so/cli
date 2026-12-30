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
		if team == "" && len(pc.Teams) > 1 {
			return nil, errors.New("no stored key is selected — run `loops auth use <name>`, pass --team <name>, or set LOOPS_API_KEY")
		}
	}

	cfg := &Config{
		EndpointURL: endpointURL(team, pc),
	}
	if team != "" {
		key, err := keyring.Get(keyringService, "key:"+team)
		if err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return nil, fmt.Errorf("could not read keyring: %w — set LOOPS_API_KEY to use a key without it", err)
		}
		cfg.APIKey = key
	}

	if cfg.APIKey == "" {
		return nil, errors.New("no API key found — set LOOPS_API_KEY, or run `loops auth login <name>` in a terminal to store a key")
	}

	return cfg, nil
}
