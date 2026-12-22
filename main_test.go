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
		"xxd a b":            "",
		"xxd -g 4 -e a":      "",
		"xxd":                "which file is to be shown in hex?",
		"xxd -g 3 a":         "a group has 1, 2, 4 or 8 bytes, and not 3",
		"xxd -b a":           "there is no option -b",
		"session":            "",
		"session foo":        "",
		"session list":       "",
		"session add foo":    "heka session takes one name, or list: in heka, :session add and :session rm make and remove them",
		"./session":          "",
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
