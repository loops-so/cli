package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/loops-so/cli/internal/config"
	"github.com/loops-so/loops-go"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"golang.org/x/term"
)

const maxAPIKeyInput = 4096

var (
	loginSkipVerify bool
	loginKeyStdin   bool
)

func readAPIKey(cmd *cobra.Command, fromStdin bool) (string, error) {
	var raw []byte
	var err error
	switch {
	// a typed key always goes through the prompt, which hides it
	case stdinIsTerminal():
		fmt.Fprintln(os.Stderr, "Get your API key at https://app.loops.so/settings?page=api")
		fmt.Fprint(os.Stderr, "Enter your API key: ")
		raw, err = term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
	case fromStdin:
		raw, err = io.ReadAll(io.LimitReader(cmd.InOrStdin(), maxAPIKeyInput+1))
		if len(raw) > maxAPIKeyInput {
			return "", errors.New("the piped input is too long to be an API key")
		}
	default:
		return "", errors.New("no terminal to type the key in — pipe it in with --key-stdin, or set LOOPS_API_KEY instead")
	}
	if err != nil {
		return "", fmt.Errorf("failed to read API key: %w", err)
	}

	apiKey := strings.TrimSpace(string(raw))
	if apiKey == "" {
		return "", errors.New("API key cannot be empty")
	}
	return apiKey, nil
}

var loginCmd = &cobra.Command{
	Use:   "login <name>",
	Short: "Authenticate with your Loops API key",
	Long:  "Authenticate with your Loops API key. To run commands without storing a key, set LOOPS_API_KEY instead.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]

		apiKey, err := readAPIKey(cmd, loginKeyStdin)
		if err != nil {
			return err
		}

		result, err := runAuthLogin(apiKey, name, loginSkipVerify)
		if err != nil {
			return err
		}

		return printAuthLoginResult(cmd, name, result)
	},
}

func printAuthLoginResult(cmd *cobra.Command, name string, result *loops.APIKeyResponse) error {
	pc, err := config.LoadPersistentConfig()
	if err != nil {
		return err
	}
	msg := fmt.Sprintf("API key saved as %q.", name)
	if result != nil {
		msg += fmt.Sprintf(" Authenticated as team: %s", result.TeamName)
	}
	if endpoint := pc.EndpointOverrides[name]; endpoint != "" {
		msg += fmt.Sprintf(" Endpoint override: %s", endpoint)
	}
	if isJSONOutput() {
		return printJSON(cmd.OutOrStdout(), Result{Success: true, Message: msg})
	}
	fmt.Fprintln(cmd.OutOrStdout(), msg)
	return nil
}

func runAuthLogin(apiKey, name string, skipVerify bool) (*loops.APIKeyResponse, error) {
	if name == "" {
		return nil, errors.New("a key name is required")
	}
	if skipVerify {
		if err := config.Save(apiKey, name); err != nil {
			return nil, err
		}
		return nil, nil
	}
	endpoint, err := config.EndpointURL(name)
	if err != nil {
		return nil, err
	}
	result, err := newAPIClient(&config.Config{EndpointURL: endpoint, APIKey: apiKey, Debug: debugFlag}).GetAPIKey(context.Background())
	if err != nil {
		return nil, fmt.Errorf("API key verification failed: %w", err)
	}
	if err := config.Save(apiKey, name); err != nil {
		return nil, err
	}
	return result, nil
}

func init() {
	loginCmd.Flags().BoolVar(&loginSkipVerify, "skip-verify", false, "Save the API key without verifying it")
	// pflag's own error repeats the value, which may be the key
	loginCmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		var invalid *pflag.InvalidValueError
		if errors.As(err, &invalid) && invalid.GetFlag().Name == "key-stdin" {
			return errors.New("pipe the API key to stdin instead of passing it as a flag value")
		}
		return err
	})
	loginCmd.Flags().BoolVar(&loginKeyStdin, "key-stdin", false, "Read the API key from piped input")
	authCmd.AddCommand(loginCmd)
}
