package cmd

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/loops-so/cli/internal/config"
	"github.com/loops-so/loops-go"
)

func TestAuthLoginReportsEndpoint(t *testing.T) {
	for _, format := range []outputFlag{"text", "json"} {
		t.Run(string(format), func(t *testing.T) {
			mockKeyring(t)
			t.Setenv("LOOPS_ENDPOINT_URL", "https://staging.example/api/v1")
			if _, err := runAuthLogin("staging-secret", "staging", true); err != nil {
				t.Fatal(err)
			}
			previous := outputFormat
			outputFormat = format
			t.Cleanup(func() { outputFormat = previous })
			command := *loginCmd
			var out bytes.Buffer
			command.SetOut(&out)
			if err := printAuthLoginResult(&command, "staging", nil); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "https://staging.example/api/v1") || strings.Contains(out.String(), "staging-secret") {
				t.Fatalf("expected saved endpoint without credentials: %s", out.String())
			}
		})
	}
}

func TestAuthLoginNeedsTerminal(t *testing.T) {
	mockKeyring(t)
	stubStdinTerminal(t, false)

	err := loginCmd.RunE(loginCmd, []string{"acme"})
	if err == nil || !strings.Contains(err.Error(), "LOOPS_API_KEY") {
		t.Fatalf("err = %v, want it to mention LOOPS_API_KEY", err)
	}
}

func TestRunAuthLogin(t *testing.T) {
	t.Run("persists endpoint after verification", func(t *testing.T) {
		serveJSON(t, http.StatusOK, `{"teamName":"Staging"}`)
		endpoint := os.Getenv("LOOPS_ENDPOINT_URL")
		if _, err := runAuthLogin("test-key", "staging", false); err != nil {
			t.Fatal(err)
		}
		t.Setenv("LOOPS_ENDPOINT_URL", "")
		t.Setenv("LOOPS_API_KEY", "")
		resolved, err := config.Load("staging")
		if err != nil {
			t.Fatal(err)
		}
		if resolved.EndpointURL != endpoint {
			t.Errorf("endpoint: got %q, want %q", resolved.EndpointURL, endpoint)
		}
	})

	t.Run("uses named team endpoint before saving credentials", func(t *testing.T) {
		serveJSON(t, http.StatusOK, `{"teamName":"Staging"}`)
		endpoint := os.Getenv("LOOPS_ENDPOINT_URL")
		t.Setenv("LOOPS_ENDPOINT_URL", "")
		data := "activeTeam: production\nteams: [production]\nendpointOverrides:\n  staging: " + endpoint + "\n"
		if err := os.WriteFile(filepath.Join(os.Getenv("LOOPS_CONFIG_DIR"), "config.yml"), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		result, err := runAuthLogin("test-key", "staging", false)
		if err != nil {
			t.Fatal(err)
		}
		if result.TeamName != "Staging" {
			t.Errorf("got team %q, want Staging", result.TeamName)
		}
	})

	t.Run("saves key and returns team name", func(t *testing.T) {
		serveJSON(t, http.StatusOK, `{"teamName":"Acme"}`)
		result, err := runAuthLogin("test-key", "acme", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &loops.APIKeyResponse{TeamName: "Acme"}
		if !reflect.DeepEqual(result, want) {
			t.Errorf("got %+v, want %+v", result, want)
		}
	})

	t.Run("returns error on api failure", func(t *testing.T) {
		serveJSON(t, http.StatusUnauthorized, `{"error":"Invalid API key"}`)
		_, err := runAuthLogin("bad-key", "acme", false)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		pc, err := config.LoadPersistentConfig()
		if err != nil {
			t.Fatal(err)
		}
		if len(pc.Teams) != 0 || len(pc.EndpointOverrides) != 0 {
			t.Fatalf("failed login saved configuration: %+v", pc)
		}
	})

	t.Run("returns error when name is empty", func(t *testing.T) {
		serveJSON(t, http.StatusOK, `{"teamName":"Acme"}`)
		_, err := runAuthLogin("test-key", "", false)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("skip-verify saves key without calling api", func(t *testing.T) {
		mockKeyring(t)
		t.Setenv("LOOPS_ENDPOINT_URL", "https://staging.example/api/v1")
		result, err := runAuthLogin("test-key", "acme", true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result != nil {
			t.Errorf("expected nil result, got %+v", result)
		}
		t.Setenv("LOOPS_ENDPOINT_URL", "")
		t.Setenv("LOOPS_API_KEY", "")
		resolved, err := config.Load("acme")
		if err != nil {
			t.Fatal(err)
		}
		if resolved.EndpointURL != "https://staging.example/api/v1" {
			t.Errorf("endpoint: got %q, want staging override", resolved.EndpointURL)
		}
	})
}
