package config

import (
	"testing"

	"github.com/pelletier/go-toml/v2"
)

func TestBotsConfigDefaultsAndParse(t *testing.T) {
	var uc UserConfig
	if err := toml.Unmarshal([]byte("[bots]\nmax_concurrent = 5\nquiet_hours = \"22:00-07:00\"\n"), &uc); err != nil {
		t.Fatal(err)
	}
	if !uc.Bots.On() || uc.Bots.ResolvedMaxConcurrent() != 5 || uc.Bots.QuietHours != "22:00-07:00" {
		t.Fatalf("parsed %+v", uc.Bots)
	}
	if !(BotsConfig{}).On() || (BotsConfig{}).ResolvedMaxConcurrent() != 3 {
		t.Fatal("zero [bots] should be on with default max")
	}
	off := false
	if (BotsConfig{Enabled: &off}).On() {
		t.Fatal("enabled=false should be off")
	}
}
