package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func runRootIn(t *testing.T, stdin string, args ...string) (string, string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	c := newRootCmd(&options{})
	c.SetArgs(args)
	c.SetOut(&out)
	c.SetErr(&errOut)
	c.SetIn(strings.NewReader(stdin))
	err := c.Execute()
	return out.String(), errOut.String(), err
}

func runRoot(t *testing.T, args ...string) (string, string, error) {
	return runRootIn(t, "", args...)
}

func TestRootGlobalFlagsExist(t *testing.T) {
	c := newRootCmd(&options{})
	for _, name := range []string{"json", "verbose"} {
		f := c.PersistentFlags().Lookup(name)
		if f == nil {
			t.Fatalf("missing global flag --%s", name)
		}
		if f.DefValue != "false" {
			t.Errorf("--%s must default to false, got %s", name, f.DefValue)
		}
	}
}

func TestUnknownCommandErrors(t *testing.T) {
	_, _, err := runRoot(t, "bogus")
	if err == nil || !strings.Contains(err.Error(), "bogus") {
		t.Errorf("unknown command must name itself in the error, got %v", err)
	}
}

func TestHelpExitsClean(t *testing.T) {
	out, _, err := runRoot(t, "--help")
	if err != nil {
		t.Fatalf("--help must not error: %v", err)
	}
	if !strings.Contains(out, "Usage") {
		t.Errorf("help must print usage, got %q", out)
	}
}

func TestVersionDefault(t *testing.T) {
	out, _, err := runRoot(t, "version")
	if err != nil {
		t.Fatal(err)
	}
	if out != "domainbitch version dev\n" {
		t.Errorf("version output %q", out)
	}
}

func TestVersionJSON(t *testing.T) {
	old := Version
	Version = "9.9.9"
	t.Cleanup(func() { Version = old })
	out, _, err := runRoot(t, "version", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if out != "{\n  \"version\": \"9.9.9\"\n}\n" {
		t.Errorf("version JSON %q", out)
	}
}
