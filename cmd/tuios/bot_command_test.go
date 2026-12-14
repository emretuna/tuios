package main

import (
	"slices"
	"testing"
)

func TestBotCommandTree(t *testing.T) {
	cmd := newBotCommand()
	if cmd.Name() != "bot" || !slices.Contains(cmd.Aliases, "bots") {
		t.Fatalf("root = %q aliases %v", cmd.Name(), cmd.Aliases)
	}
	var names []string
	for _, sub := range cmd.Commands() {
		names = append(names, sub.Name())
	}
	for _, want := range []string{"templates", "new", "ls", "info", "run", "stop", "enable", "disable", "edit", "logs", "rm"} {
		if !slices.Contains(names, want) {
			t.Errorf("bot subcommands %v missing %q", names, want)
		}
	}
}

func TestBotNewParamsScheduleSugar(t *testing.T) {
	p, err := botNewParams(botNewOptions{ID: "b1", Cron: "0 9 * * 1-5", Args: []string{"base_branch=main"}, Runtime: "tui"})
	if err != nil {
		t.Fatal(err)
	}
	if p["schedule"] != "cron:0 9 * * 1-5" || p["id"] != "b1" {
		t.Fatalf("params = %v", p)
	}
	args := p["args"].(map[string]string)
	if args["base_branch"] != "main" {
		t.Fatalf("args = %v", args)
	}
	p, err = botNewParams(botNewOptions{ID: "b1", Every: "30m"})
	if err != nil || p["schedule"] != "every:30m" {
		t.Fatalf("every params = %v err=%v", p, err)
	}
	p, err = botNewParams(botNewOptions{ID: "b1", At: "2026-01-02 09:00"})
	if err != nil || p["schedule"] != "once:2026-01-02 09:00" {
		t.Fatalf("at params = %v err=%v", p, err)
	}
	if _, err := botNewParams(botNewOptions{ID: "b1", Cron: "* * * * *", Every: "1h"}); err == nil {
		t.Fatal("two schedule flags should fail")
	}
	if _, err := botNewParams(botNewOptions{ID: "b1", Args: []string{"noequals"}}); err == nil {
		t.Fatal("malformed --arg should fail")
	}
	p, err = botNewParams(botNewOptions{ID: "b1", Disabled: true, Grants: []string{"read"}})
	if err != nil || p["enabled"] != false {
		t.Fatalf("disabled params = %v err=%v", p, err)
	}
}
