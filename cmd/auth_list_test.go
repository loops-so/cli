package cmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/loops-so/cli/internal/config"
)

func TestAuthListEndpoints(t *testing.T) {
	for _, withOverride := range []bool{false, true} {
		for _, format := range []outputFlag{"text", "json"} {
			t.Run(string(format)+map[bool]string{false: " without override", true: " with override"}[withOverride], func(t *testing.T) {
				mockKeyring(t)
				t.Setenv("LOOPS_ENDPOINT_URL", "")
				if err := config.Save("production-secret", "production"); err != nil {
					t.Fatal(err)
				}
				if withOverride {
					t.Setenv("LOOPS_ENDPOINT_URL", "https://staging.example/api/v1")
					if err := config.Save("staging-secret", "staging"); err != nil {
						t.Fatal(err)
					}
				}
				t.Setenv("LOOPS_ENDPOINT_URL", "https://unrelated.example/api/v1")
				previous := outputFormat
				outputFormat = format
				t.Cleanup(func() { outputFormat = previous })
				command := *authListCmd
				var out bytes.Buffer
				command.SetOut(&out)
				if err := command.RunE(&command, nil); err != nil {
					t.Fatal(err)
				}
				if strings.Contains(out.String(), "staging-secret") || strings.Contains(out.String(), "production-secret") || strings.Contains(out.String(), "unrelated.example") {
					t.Fatal("list leaked a key or used the environment endpoint")
				}
				if format == "json" {
					var entries []map[string]any
					if err := json.Unmarshal(out.Bytes(), &entries); err != nil {
						t.Fatal(err)
					}
					if _, exists := entries[0]["endpointUrl"]; exists {
						t.Fatal("default entry has endpoint override")
					}
					if withOverride && entries[1]["endpointUrl"] != "https://staging.example/api/v1" {
						t.Fatalf("missing endpoint override: %v", entries[1])
					}
				} else if strings.Contains(out.String(), "ENDPOINT URL") != withOverride || (withOverride && !strings.Contains(out.String(), "https://staging.example/api/v1")) {
					t.Fatalf("unexpected endpoint column: %s", out.String())
				}
			})
		}
	}
}

func TestRunAuthList(t *testing.T) {
	t.Run("returns empty list when no keys stored", func(t *testing.T) {
		mockKeyring(t)
		entries, activeTeam, err := runAuthList()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 0 {
			t.Errorf("got %d entries, want 0", len(entries))
		}
		if activeTeam != "" {
			t.Errorf("got activeTeam %q, want empty", activeTeam)
		}
	})

	t.Run("returns stored keys", func(t *testing.T) {
		mockKeyring(t)
		config.Save("key-abc1234", "acme")
		config.Save("key-xyz5678", "work")

		entries, _, err := runAuthList()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 2 {
			t.Fatalf("got %d entries, want 2", len(entries))
		}
		if entries[0].Name != "acme" || entries[0].APIKey != "key-abc1234" {
			t.Errorf("entry 0: got {%q, %q}, want {acme, key-abc1234}", entries[0].Name, entries[0].APIKey)
		}
		if entries[1].Name != "work" || entries[1].APIKey != "key-xyz5678" {
			t.Errorf("entry 1: got {%q, %q}, want {work, key-xyz5678}", entries[1].Name, entries[1].APIKey)
		}
	})

	t.Run("returns active team", func(t *testing.T) {
		mockKeyring(t)
		config.Save("key-abc1234", "acme")
		config.Save("key-xyz5678", "work")
		config.SetActiveTeam("acme")

		_, activeTeam, err := runAuthList()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if activeTeam != "acme" {
			t.Errorf("got activeTeam %q, want %q", activeTeam, "acme")
		}
	})
}
