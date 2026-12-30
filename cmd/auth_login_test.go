package cmd

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"os/exec"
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

func TestAuthLoginWithoutTerminal(t *testing.T) {
	for _, tt := range []struct {
		name     string
		keyStdin bool
		stdin    string
		status   int
		wantKey  string
		wantErr  string
	}{
		{name: "asks for another way to pass the key", stdin: "secret-key\n", status: http.StatusOK, wantErr: "--key-stdin"},
		{name: "reads the key from stdin", keyStdin: true, stdin: "secret-key\r\n", status: http.StatusOK, wantKey: "secret-key"},
		{name: "rejects empty stdin", keyStdin: true, stdin: "\n", status: http.StatusOK, wantErr: "cannot be empty"},
		{name: "rejects input that is too long", keyStdin: true, stdin: "secret-key" + strings.Repeat(" ", maxAPIKeyInput), status: http.StatusOK, wantErr: "too long"},
		{name: "does not save a rejected key", keyStdin: true, stdin: "secret-key\n", status: http.StatusUnauthorized, wantErr: "verification failed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			serveJSON(t, tt.status, `{"teamName":"Acme"}`)
			t.Setenv("LOOPS_API_KEY", "")
			stubStdinTerminal(t, false)
			loginKeyStdin = tt.keyStdin
			t.Cleanup(func() { loginKeyStdin = false })

			command := *loginCmd
			var out bytes.Buffer
			command.SetOut(&out)
			command.SetIn(strings.NewReader(tt.stdin))
			err := command.RunE(&command, []string{"acme"})

			if tt.wantErr == "" && err != nil {
				t.Fatal(err)
			}
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
			}
			if strings.Contains(fmt.Sprint(out.String(), err), "secret-key") {
				t.Errorf("key was printed: %q, %v", out.String(), err)
			}
			saved, _ := config.Get("acme")
			if saved != tt.wantKey {
				t.Errorf("saved key = %q, want %q", saved, tt.wantKey)
			}
		})
	}
}

func TestAuthLoginHidesKeyPassedAsFlagValue(t *testing.T) {
	if args := os.Getenv("LOOPS_TEST_ARGS"); args != "" {
		version = "dev" // skips the update check
		os.Args = strings.Fields(args)
		Execute()
		return
	}

	for _, args := range []string{
		"loops auth login acme --key-stdin=secret-key",
		"loops -o json auth login acme --key-stdin=secret-key",
	} {
		t.Run(args, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			child := exec.Command(os.Args[0], "-test.run=^TestAuthLoginHidesKeyPassedAsFlagValue$")
			child.Env = append(os.Environ(), "LOOPS_TEST_ARGS="+args, "LOOPS_CONFIG_DIR="+t.TempDir())
			child.Stdout, child.Stderr = &stdout, &stderr

			if err := child.Run(); err == nil {
				t.Error("want a non-zero exit")
			}
			output := stdout.String() + stderr.String()
			if strings.Contains(output, "secret-key") {
				t.Errorf("key was printed: %q", output)
			}
			if !strings.Contains(output, "instead of passing it as a flag value") {
				t.Errorf("output = %q, want it to explain the flag", output)
			}
		})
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
