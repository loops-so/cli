package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestEndpointOverridesPersistence(t *testing.T) {
	t.Run("omitted by default", func(t *testing.T) {
		setup(t)
		if err := Save("test-key", "acme"); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(os.Getenv("LOOPS_CONFIG_DIR"), "config.yml"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "endpointOverrides") {
			t.Fatalf("unexpected endpointOverrides in default config: %s", data)
		}
	})
	t.Run("preserved by auth changes", func(t *testing.T) {
		setup(t)
		configPath := filepath.Join(os.Getenv("LOOPS_CONFIG_DIR"), "config.yml")
		if err := os.WriteFile(configPath, []byte("teams: [staging]\nendpointOverrides:\n  staging: https://staging.example/api/v1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, action := range []func() error{
			func() error { return Save("staging-key", "staging") },
			func() error { return SetActiveTeam("staging") },
		} {
			if err := action(); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(configPath)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), "staging: https://staging.example/api/v1") {
				t.Fatalf("endpoint override lost: %s", data)
			}
		}
	})
}

func TestSaveEndpointOverride(t *testing.T) {
	for _, tt := range []struct {
		name, endpoint, existing, want string
	}{
		{name: "saves custom endpoint", endpoint: "https://staging.example/api/v1", want: "https://staging.example/api/v1"},
		{name: "omits default endpoint", endpoint: DefaultEndpointURL},
		{name: "normalizes default endpoint", endpoint: " HTTPS://APP.LOOPS.SO/api/v1/// ", existing: "https://old.example/api/v1"},
		{name: "normalizes custom endpoint preserving path case", endpoint: " HTTPS://STAGING.EXAMPLE/api/V1/// ", want: "https://staging.example/api/V1"},
		{name: "omits unset endpoint"},
		{name: "preserves existing when unset", existing: "https://old.example/api/v1", want: "https://old.example/api/v1"},
		{name: "updates existing override", existing: "https://old.example/api/v1", endpoint: "https://staging.example/api/v1", want: "https://staging.example/api/v1"},
		{name: "clears override for explicit default", existing: "https://old.example/api/v1", endpoint: DefaultEndpointURL},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setup(t)
			t.Setenv("LOOPS_ENDPOINT_URL", tt.endpoint)
			pc := &PersistentConfig{EndpointOverrides: map[string]string{"other": "https://other.example/api/v1"}}
			if tt.existing != "" {
				pc.EndpointOverrides["staging"] = tt.existing
			}
			if err := SavePersistentConfig(pc); err != nil {
				t.Fatal(err)
			}
			if err := Save("staging-key", "staging"); err != nil {
				t.Fatal(err)
			}
			pc, err := LoadPersistentConfig()
			if err != nil {
				t.Fatal(err)
			}
			if got := pc.EndpointOverrides["staging"]; got != tt.want {
				t.Errorf("endpoint override: got %q, want %q", got, tt.want)
			}
			if got := pc.EndpointOverrides["other"]; got != "https://other.example/api/v1" {
				t.Errorf("other team's override changed: %q", got)
			}
		})
	}
}

func TestDeleteEndpointOverride(t *testing.T) {
	setup(t)
	pc := &PersistentConfig{
		ActiveTeam:        "staging",
		Teams:             []string{"staging", "other"},
		EndpointOverrides: map[string]string{"staging": "https://staging.example/api/v1", "other": "https://other.example/api/v1"},
	}
	if err := SavePersistentConfig(pc); err != nil {
		t.Fatal(err)
	}
	if err := Delete("staging"); err != nil {
		t.Fatal(err)
	}
	pc, err := LoadPersistentConfig()
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := pc.EndpointOverrides["staging"]; exists {
		t.Fatal("deleted team's endpoint override remains")
	}
	if pc.EndpointOverrides["other"] != "https://other.example/api/v1" {
		t.Fatal("other team's override changed")
	}
	t.Setenv("LOOPS_ENDPOINT_URL", "")
	endpoint, err := EndpointURL("staging")
	if err != nil || endpoint != DefaultEndpointURL {
		t.Fatalf("reused name resolves to %q, %v; want default", endpoint, err)
	}
}

func setup(t *testing.T) {
	t.Helper()
	keyring.MockInit()
	t.Setenv("LOOPS_CONFIG_DIR", t.TempDir())
}

func TestSave(t *testing.T) {
	t.Run("names LOOPS_API_KEY when the keyring cannot be written", func(t *testing.T) {
		setup(t)
		keyring.MockInitWithError(errors.New("locked"))

		err := Save("some-key", "acme")
		if err == nil || !strings.Contains(err.Error(), "LOOPS_API_KEY") || !strings.Contains(err.Error(), "locked") {
			t.Fatalf("err = %v, want the keyring error and LOOPS_API_KEY", err)
		}
	})

	t.Run("errors when name is empty", func(t *testing.T) {
		setup(t)
		if err := Save("my-key", ""); err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("stores api key in keyring under team name", func(t *testing.T) {
		setup(t)

		if err := Save("my-key", "acme"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		got, err := keyring.Get(keyringService, "key:acme")
		if err != nil {
			t.Fatalf("could not read keyring: %v", err)
		}
		if got != "my-key" {
			t.Errorf("got %q, want %q", got, "my-key")
		}
	})

	t.Run("writes config file with active team", func(t *testing.T) {
		setup(t)

		if err := Save("my-key", "acme"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		pc, err := LoadPersistentConfig()
		if err != nil {
			t.Fatalf("LoadPersistentConfig: %v", err)
		}
		if pc.ActiveTeam != "acme" {
			t.Errorf("activeTeam: got %q, want %q", pc.ActiveTeam, "acme")
		}
		if len(pc.Teams) != 1 || pc.Teams[0] != "acme" {
			t.Errorf("teams: got %v, want [acme]", pc.Teams)
		}
	})

	t.Run("overwrites existing key value in keyring", func(t *testing.T) {
		setup(t)
		Save("old-key", "acme")

		if err := Save("new-key", "acme"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		got, err := keyring.Get(keyringService, "key:acme")
		if err != nil {
			t.Fatalf("could not read keyring: %v", err)
		}
		if got != "new-key" {
			t.Errorf("got %q, want %q", got, "new-key")
		}
	})

	t.Run("appends new team without duplicates", func(t *testing.T) {
		setup(t)
		Save("key1", "acme")
		Save("key2", "work")
		Save("key3", "acme") // re-save same name

		pc, err := LoadPersistentConfig()
		if err != nil {
			t.Fatalf("LoadPersistentConfig: %v", err)
		}
		if len(pc.Teams) != 2 {
			t.Errorf("teams: got %v, want [acme work]", pc.Teams)
		}
	})

	t.Run("sets active team to the saved team", func(t *testing.T) {
		setup(t)
		Save("key1", "acme")
		Save("key2", "work")

		pc, err := LoadPersistentConfig()
		if err != nil {
			t.Fatalf("LoadPersistentConfig: %v", err)
		}
		if pc.ActiveTeam != "work" {
			t.Errorf("activeTeam: got %q, want %q", pc.ActiveTeam, "work")
		}
	})
}

func TestSetActiveTeam(t *testing.T) {
	t.Run("sets active team", func(t *testing.T) {
		setup(t)
		Save("key1", "acme")
		Save("key2", "work") // work is now active

		if err := SetActiveTeam("acme"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		pc, err := LoadPersistentConfig()
		if err != nil {
			t.Fatalf("LoadPersistentConfig: %v", err)
		}
		if pc.ActiveTeam != "acme" {
			t.Errorf("got %q, want %q", pc.ActiveTeam, "acme")
		}
	})

	t.Run("errors when name not in teams list", func(t *testing.T) {
		setup(t)

		if err := SetActiveTeam("nonexistent"); err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("clears active team when name is empty", func(t *testing.T) {
		setup(t)
		Save("key1", "acme")

		if err := SetActiveTeam(""); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		pc, err := LoadPersistentConfig()
		if err != nil {
			t.Fatalf("LoadPersistentConfig: %v", err)
		}
		if pc.ActiveTeam != "" {
			t.Errorf("got %q, want empty", pc.ActiveTeam)
		}
	})
}

func TestListKeys(t *testing.T) {
	t.Run("returns empty slice when no teams configured", func(t *testing.T) {
		setup(t)

		entries, err := ListKeys()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 0 {
			t.Errorf("got %d entries, want 0", len(entries))
		}
	})

	t.Run("returns keys in config order", func(t *testing.T) {
		setup(t)
		Save("key-a", "acme")
		Save("key-b", "work")

		entries, err := ListKeys()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 2 {
			t.Fatalf("got %d entries, want 2", len(entries))
		}
		if entries[0].Name != "acme" || entries[0].APIKey != "key-a" {
			t.Errorf("entry 0: got {%q, %q}, want {acme, key-a}", entries[0].Name, entries[0].APIKey)
		}
		if entries[1].Name != "work" || entries[1].APIKey != "key-b" {
			t.Errorf("entry 1: got {%q, %q}, want {work, key-b}", entries[1].Name, entries[1].APIKey)
		}
	})

	t.Run("returns empty api key when keyring entry missing", func(t *testing.T) {
		setup(t)
		Save("key-a", "acme")
		keyring.Delete(keyringService, "key:acme")

		entries, err := ListKeys()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 1 {
			t.Fatalf("got %d entries, want 1", len(entries))
		}
		if entries[0].APIKey != "" {
			t.Errorf("got %q, want empty string", entries[0].APIKey)
		}
	})
}

func TestDelete(t *testing.T) {
	t.Run("errors when name is empty", func(t *testing.T) {
		setup(t)
		if err := Delete(""); err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("removes the named key from keyring and teams list", func(t *testing.T) {
		setup(t)
		Save("key1", "acme")
		Save("key2", "work")

		if err := Delete("acme"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		_, err := keyring.Get(keyringService, "key:acme")
		if err != keyring.ErrNotFound {
			t.Errorf("expected ErrNotFound for acme, got %v", err)
		}

		pc, err := LoadPersistentConfig()
		if err != nil {
			t.Fatalf("LoadPersistentConfig: %v", err)
		}
		if len(pc.Teams) != 1 || pc.Teams[0] != "work" {
			t.Errorf("teams: got %v, want [work]", pc.Teams)
		}
	})

	t.Run("clears activeTeam when the active team is deleted", func(t *testing.T) {
		setup(t)
		Save("key1", "acme")
		Save("key2", "work") // work is now active

		if err := Delete("work"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		pc, err := LoadPersistentConfig()
		if err != nil {
			t.Fatalf("LoadPersistentConfig: %v", err)
		}
		if pc.ActiveTeam != "" {
			t.Errorf("activeTeam: got %q, want empty", pc.ActiveTeam)
		}
	})

	t.Run("no error when key not in keyring", func(t *testing.T) {
		setup(t)
		if err := Delete("nonexistent"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
