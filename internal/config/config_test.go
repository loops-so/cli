package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestLoadEndpointOverrides(t *testing.T) {
	for _, tt := range []struct {
		name, activeTeam, teamOverride, envEndpoint, want string
		teams                                             string
	}{
		{name: "active team", activeTeam: "staging", teams: "[production, staging]", want: "https://staging.example/api/v1"},
		{name: "explicit team", activeTeam: "production", teamOverride: "staging", teams: "[production, staging]", want: "https://staging.example/api/v1"},
		{name: "sole team", teams: "[staging]", want: "https://staging.example/api/v1"},
		{name: "team without override", activeTeam: "production", teams: "[production, staging]", want: DefaultEndpointURL},
		{name: "no selected team", teams: "[production, staging]", want: DefaultEndpointURL},
		{name: "environment wins", activeTeam: "staging", teams: "[staging]", envEndpoint: "https://env.example/api/v1", want: "https://env.example/api/v1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setup(t)
			t.Setenv("LOOPS_API_KEY", "")
			keyring.Set(keyringService, "key:staging", "staging-key")
			keyring.Set(keyringService, "key:production", "production-key")
			if tt.name == "no selected team" {
				t.Setenv("LOOPS_API_KEY", "env-key")
			}
			t.Setenv("LOOPS_ENDPOINT_URL", tt.envEndpoint)
			data := "activeTeam: " + tt.activeTeam + "\nteams: " + tt.teams + "\nendpointOverrides:\n  staging: https://staging.example/api/v1\n"
			if err := os.WriteFile(filepath.Join(os.Getenv("LOOPS_CONFIG_DIR"), "config.yml"), []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(tt.teamOverride)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.EndpointURL != tt.want {
				t.Errorf("endpoint: got %q, want %q", cfg.EndpointURL, tt.want)
			}
		})
	}
}

func TestEnvironmentKeyIgnoresConfig(t *testing.T) {
	for _, configData := range []string{
		"activeTeam: staging\nteams: [staging]\nendpointOverrides:\n  staging: https://stored.example/api/v1\n",
		"invalid: [yaml",
	} {
		for _, endpoint := range []string{"", " https://ENV.example/api/v1/ "} {
			t.Run(configData+endpoint, func(t *testing.T) {
				setup(t)
				t.Setenv("LOOPS_API_KEY", "env-key")
				t.Setenv("LOOPS_ENDPOINT_URL", endpoint)
				if err := os.WriteFile(filepath.Join(os.Getenv("LOOPS_CONFIG_DIR"), "config.yml"), []byte(configData), 0o600); err != nil {
					t.Fatal(err)
				}
				cfg, err := Load("staging")
				if err != nil {
					t.Fatal(err)
				}
				want := DefaultEndpointURL
				if endpoint != "" {
					want = "https://env.example/api/v1"
				}
				if cfg.APIKey != "env-key" || cfg.EndpointURL != want {
					t.Errorf("got %+v, want env key with endpoint %q", cfg, want)
				}
			})
		}
	}
}

func TestLoad(t *testing.T) {
	t.Run("errors when no credentials are set", func(t *testing.T) {
		setup(t)
		t.Setenv("LOOPS_API_KEY", "")
		t.Setenv("LOOPS_ENDPOINT_URL", "")

		_, err := Load("")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		for _, want := range []string{"LOOPS_API_KEY", "loops auth login"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q should mention %s", err, want)
			}
		}
	})

	t.Run("uses team override when provided", func(t *testing.T) {
		setup(t)
		t.Setenv("LOOPS_API_KEY", "")
		t.Setenv("LOOPS_ENDPOINT_URL", "")
		Save("other-key", "other")
		keyring.Set(keyringService, "key:acme", "acme-key")

		cfg, err := Load("acme")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.APIKey != "acme-key" {
			t.Errorf("got %q, want %q", cfg.APIKey, "acme-key")
		}
	})

	t.Run("errors when team override key not in keyring", func(t *testing.T) {
		setup(t)
		t.Setenv("LOOPS_API_KEY", "")

		_, err := Load("nonexistent")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("errors when activeTeam is set but key not in keyring", func(t *testing.T) {
		setup(t)
		t.Setenv("LOOPS_API_KEY", "")
		t.Setenv("LOOPS_ENDPOINT_URL", "")

		if err := Save("some-key", "acme"); err != nil {
			t.Fatalf("Save: %v", err)
		}
		keyring.Delete(keyringService, "key:acme")

		_, err := Load("")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("asks to pick a key when several are stored and none is active", func(t *testing.T) {
		setup(t)
		t.Setenv("LOOPS_API_KEY", "")
		SavePersistentConfig(&PersistentConfig{Teams: []string{"acme", "other"}})

		_, err := Load("")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		for _, want := range []string{"loops auth use", "--team", "LOOPS_API_KEY"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q should mention %s", err, want)
			}
		}
	})

	t.Run("names LOOPS_API_KEY when the keyring cannot be read", func(t *testing.T) {
		setup(t)
		t.Setenv("LOOPS_API_KEY", "")
		keyring.MockInitWithError(errors.New("locked"))

		_, err := Load("acme")
		if err == nil || !strings.Contains(err.Error(), "LOOPS_API_KEY") || !strings.Contains(err.Error(), "locked") {
			t.Fatalf("err = %v, want the keyring error and LOOPS_API_KEY", err)
		}
	})

	t.Run("uses sole key when no active team is set", func(t *testing.T) {
		setup(t)
		t.Setenv("LOOPS_API_KEY", "")
		t.Setenv("LOOPS_ENDPOINT_URL", "")

		keyring.Set(keyringService, "key:acme", "acme-key")
		SavePersistentConfig(&PersistentConfig{Teams: []string{"acme"}})

		cfg, err := Load("")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.APIKey != "acme-key" {
			t.Errorf("got %q, want %q", cfg.APIKey, "acme-key")
		}
	})

	t.Run("reads api key from active team", func(t *testing.T) {
		setup(t)
		t.Setenv("LOOPS_API_KEY", "")
		t.Setenv("LOOPS_ENDPOINT_URL", "")

		if err := Save("keyring-key", "myteam"); err != nil {
			t.Fatalf("Save: %v", err)
		}

		cfg, err := Load("")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.APIKey != "keyring-key" {
			t.Errorf("got %q, want %q", cfg.APIKey, "keyring-key")
		}
	})

	t.Run("env var overrides keyring api key", func(t *testing.T) {
		setup(t)
		if err := Save("keyring-key", "myteam"); err != nil {
			t.Fatalf("Save: %v", err)
		}
		t.Setenv("LOOPS_API_KEY", "env-key")
		t.Setenv("LOOPS_ENDPOINT_URL", "")

		cfg, err := Load("")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.APIKey != "env-key" {
			t.Errorf("got %q, want %q", cfg.APIKey, "env-key")
		}
	})

	t.Run("defaults endpoint URL", func(t *testing.T) {
		setup(t)
		t.Setenv("LOOPS_API_KEY", "some-key")
		t.Setenv("LOOPS_ENDPOINT_URL", "")

		cfg, err := Load("")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.EndpointURL != DefaultEndpointURL {
			t.Errorf("got %q, want %q", cfg.EndpointURL, DefaultEndpointURL)
		}
	})

	t.Run("env var overrides endpoint URL", func(t *testing.T) {
		setup(t)
		t.Setenv("LOOPS_API_KEY", "some-key")
		t.Setenv("LOOPS_ENDPOINT_URL", "https://custom.example.com/api")

		cfg, err := Load("")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.EndpointURL != "https://custom.example.com/api" {
			t.Errorf("got %q, want %q", cfg.EndpointURL, "https://custom.example.com/api")
		}
	})
}
