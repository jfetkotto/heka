package main

import (
	"strings"
	"testing"
)

func TestCommand(t *testing.T) {
	for args, want := range map[string]string{
		"":                   "",
		"main.go":            "",
		"main.go setup":      "",
		"./setup":            "",
		"-- -x":              "",
		"setup":              "",
		"setup update":       "",
		"version":            "",
		"diff":               "",
		"merge":              "",
		"merge b o t f":      "",
		"merge a":            "heka merge takes nothing, or what git mergetool has: BASE OURS THEIRS FILE",
		"diff a b":           "",
		"tutorial":           "",
		"tutorial restart":   "",
		"tutorial again":     "there is no tutorial again",
		"health":             "",
		"health go":          "",
		"health go c":        "there is no health go c",
		"help":               "",
		"--help":             "",
		"setup --update":     "there is no setup --update",
		"setup upgrade":      "there is no setup upgrade",
		"setup update again": "there is no setup update again",
		"version main.go":    "there is no version main.go",
		"-x":                 "there is no -x",
	} {
		run, err := command(strings.Fields(args))
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != want || (run == nil) != (want != "") {
			t.Errorf("heka %s gives error %q, want %q", args, got, want)
		}
	}
}
