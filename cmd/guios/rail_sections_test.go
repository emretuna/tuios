package main

import (
	"slices"
	"testing"

	"github.com/Gaurav-Gosain/tuios/internal/config"
)

func TestRailOrderBots(t *testing.T) {
	cases := []struct {
		src  string
		want []string
	}{
		{"", railDefaultOrder},
		{config.SidebarDefaultSections, railDefaultOrder},
		{"sessions,terminals,agents,spacer,git,files", []string{"sessions", "agents", "files"}},
		{"agents,bots,files,sessions", []string{"agents", "bots", "files", "sessions"}},
		{"files,agents,bots", []string{"files", "agents", "bots"}},
		{"sessions,files", []string{"sessions", "files"}},
	}
	for _, tc := range cases {
		if got := railOrder(tc.src); !slices.Equal(got, tc.want) {
			t.Errorf("railOrder(%q) = %v, want %v", tc.src, got, tc.want)
		}
	}
}
