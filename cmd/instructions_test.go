package cmd

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
)

func TestInstructionsCmd(t *testing.T) {
	var out bytes.Buffer
	command := *instructionsCmd
	command.SetOut(&out)
	if err := command.RunE(&command, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "LOOPS_API_KEY") {
		t.Error("instructions should name LOOPS_API_KEY")
	}

	lines := regexp.MustCompile(`(?m)\bloops [a-z].*$`).FindAllString(out.String(), -1)
	if len(lines) == 0 {
		t.Fatal("no commands found")
	}
	flag := regexp.MustCompile(` (--?)([a-z][a-z-]*)`)
	for _, line := range lines {
		found, _, err := rootCmd.Find(strings.Fields(line)[1:])
		if err != nil || !found.Runnable() {
			t.Errorf("%q is not a command: %v", line, err)
			continue
		}
		found.InitDefaultHelpFlag()
		found.InheritedFlags() // adds the persistent flags to Flags
		for _, match := range flag.FindAllStringSubmatch(line, -1) {
			lookup := found.Flags().Lookup
			if match[1] == "-" {
				lookup = found.Flags().ShorthandLookup
			}
			if lookup(match[2]) == nil {
				t.Errorf("%q: %s has no %s flag", line, found.CommandPath(), strings.TrimSpace(match[0]))
			}
		}
	}
}
