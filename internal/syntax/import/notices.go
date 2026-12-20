package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// alsoUsed are the grammars that language.go has.
var alsoUsed = strings.Fields("go toml yaml markdown markdown_inline json tcl bash")

// writeNotices writes the licences of the grammars to the directory licenses. The
// grammars are in the program, so these have to go with it.
func writeNotices(used []string, converted string) error {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/odvcencio/gotreesitter").Output()
	if err != nil {
		return err
	}
	root := strings.TrimSpace(string(out))
	data, err := os.ReadFile(filepath.Join(root, "licenses", "grammars.json"))
	if err != nil {
		return err
	}
	var all struct {
		Entries []struct {
			Name, Repo, Ref, SPDX string
			Holders               []string `json:"copyright_holders"`
		}
	}
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	all0 := used
	used = append(slices.Clone(used), alsoUsed...)
	var sb strings.Builder
	sb.WriteString("The grammars in heka, all as gotreesitter has converted them, and their licences.\n" +
		"The texts of the licences are in the files next to this one.\n")
	copies := map[string]string{"gotreesitter.txt": "LICENSE"}
	for _, e := range all.Entries {
		if !slices.Contains(used, e.Name) {
			continue
		}
		used = slices.DeleteFunc(used, func(s string) bool { return s == e.Name })
		if strings.Contains(e.SPDX, "GPL") {
			return fmt.Errorf("%s is under %s", e.Name, e.SPDX)
		}
		fmt.Fprintf(&sb, "\n%s: %s\n  %s at %s\n", e.Name, e.SPDX, e.Repo, e.Ref)
		for _, h := range e.Holders {
			fmt.Fprintf(&sb, "  %s\n", h)
		}
		for word := range strings.FieldsSeq(e.SPDX) {
			if _, err := os.Stat(filepath.Join(root, "licenses", "texts", word+".txt")); err == nil {
				copies[word+".txt"] = "licenses/texts/" + word + ".txt"
			}
		}
		notice := "licenses/notices/" + e.Name + "-NOTICE.txt"
		if _, err := os.Stat(filepath.Join(root, notice)); err == nil {
			copies[e.Name+"-NOTICE.txt"] = notice
		}
	}
	if used = slices.DeleteFunc(used, func(s string) bool { return s == "lean" }); len(used) > 0 {
		return fmt.Errorf("no licence known for %s", strings.Join(used, ", "))
	}
	if slices.Contains(all0, "lean") {
		sb.WriteString("\nlean: MIT\n  a part of gotreesitter, see gotreesitter.txt\n")
	}
	sb.WriteString("\nThose that heka has converted itself from the sources named. The source of each can\n" +
		"be had there. What is in its licence file follows, if that is not one of the long ones.\n" + converted)
	if err := os.RemoveAll("licenses"); err != nil {
		return err
	}
	if err := os.MkdirAll("licenses", 0o755); err != nil {
		return err
	}
	for to, from := range copies {
		data, err := os.ReadFile(filepath.Join(root, from))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join("licenses", to), data, 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile("licenses/GRAMMARS.txt", []byte(sb.String()), 0o644)
}
