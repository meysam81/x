package config

import (
	"slices"
	"testing"
)

func TestLoadReadsPrefixedEnv(t *testing.T) {
	t.Setenv("APPX_SERVER_PORT", "9090")
	t.Setenv("APPX_FEATURE__FLAG", "on")
	t.Setenv("APPX_HOSTS", "a b")
	t.Setenv("OTHER_PORT", "1")

	c, err := NewConfig(WithEnvPrefix("APPX_"))
	if err != nil {
		t.Fatalf("NewConfig: %v", err)
	}

	// A single underscore is the path delimiter.
	if got := c.String("server.port"); got != "9090" {
		t.Errorf("server.port = %q, want %q", got, "9090")
	}
	// A double underscore becomes a hyphen inside one key.
	if got := c.String("feature-flag"); got != "on" {
		t.Errorf("feature-flag = %q, want %q", got, "on")
	}
	// A value with spaces becomes a list.
	if got, want := c.Strings("hosts"), []string{"a", "b"}; !slices.Equal(got, want) {
		t.Errorf("hosts = %q, want %q", got, want)
	}
	// A variable without the prefix stays out.
	if c.Exists("other.port") || c.Exists("port") {
		t.Errorf("a variable without the prefix was loaded: %v", c.Keys())
	}
}
