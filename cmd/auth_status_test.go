package cmd

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestRunAuthStatus(t *testing.T) {
	t.Run("ignores malformed config with environment credentials", func(t *testing.T) {
		serveJSON(t, http.StatusOK, `{"teamName":"Env Team"}`)
		if err := os.WriteFile(filepath.Join(os.Getenv("LOOPS_CONFIG_DIR"), "config.yml"), []byte("invalid: [yaml"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, response, pc, err := runAuthStatus()
		if err != nil {
			t.Fatal(err)
		}
		if response.TeamName != "Env Team" || pc.ActiveTeam != "" {
			t.Fatalf("unexpected status: %+v, %+v", response, pc)
		}
	})
	t.Run("returns config and team name", func(t *testing.T) {
		serveJSON(t, http.StatusOK, `{"teamName":"Acme"}`)
		cfg, keyResp, pc, err := runAuthStatus()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.APIKey == "" {
			t.Error("expected APIKey to be set")
		}
		if cfg.EndpointURL == "" {
			t.Error("expected EndpointURL to be set")
		}
		if keyResp.TeamName != "Acme" {
			t.Errorf("got team %q, want %q", keyResp.TeamName, "Acme")
		}
		if pc == nil {
			t.Error("expected PersistentConfig to be set")
		}
	})

	t.Run("returns error when no key set", func(t *testing.T) {
		mockKeyring(t)
		t.Setenv("LOOPS_API_KEY", "")
		_, _, _, err := runAuthStatus()
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("returns error on api failure", func(t *testing.T) {
		serveJSON(t, http.StatusUnauthorized, `{"error":"Invalid API key"}`)
		_, _, _, err := runAuthStatus()
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}
