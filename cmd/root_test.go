package cmd

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"charm.land/fang/v2"
	"github.com/spf13/cobra"
)

func TestAuthHelpNamesEnvironmentVariable(t *testing.T) {
	for _, cmd := range []*cobra.Command{authCmd, loginCmd} {
		if !strings.Contains(cmd.Long, "LOOPS_API_KEY") {
			t.Errorf("%s help = %q, want it to name LOOPS_API_KEY", cmd.Name(), cmd.Long)
		}
	}
}

func TestHelpSections(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want bool
	}{
		{args: []string{"--help"}, want: true},
		{args: []string{"child", "--help"}},
	} {
		root := &cobra.Command{Use: "loops"}
		root.AddCommand(&cobra.Command{Use: "child", Run: func(*cobra.Command, []string) {}})
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetArgs(tt.args)
		if err := fang.Execute(context.Background(), root, fang.WithHelpSections(helpSections)); err != nil {
			t.Fatal(err)
		}
		for _, text := range []string{"FOR AGENTS", "LOOPS_API_KEY", "loops instructions", "-o json", "https://loops.so/docs/cli"} {
			if got := strings.Contains(out.String(), text); got != tt.want {
				t.Errorf("%v: help contains %q = %v, want %v", tt.args, text, got, tt.want)
			}
		}
	}
}
