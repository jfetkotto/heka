package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLanguages(t *testing.T) {
	dir := t.TempDir()
	if l, err := LoadLanguages(dir); err != nil || !l.Server["gopls"].Enable || !l.Server["sigils"].Enable {
		t.Errorf("without a file there is %+v, %v", l, err)
	}
	load := func(s string) (Languages, error) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		return LoadLanguages(dir)
	}
	l, err := load("[server.gopls.settings]\nstaticcheck = true\n[server.sigils]\nenable = false\n[server.x]\ncommand = ['x', '-v']\nlanguages = ['sh']\n")
	if err != nil {
		t.Fatal(err)
	}
	if s := l.Server["gopls"]; !s.Enable || !reflect.DeepEqual(s.Command, []string{"gopls"}) || s.Settings["staticcheck"] != true {
		t.Errorf("gopls is %+v", s)
	}
	if s := l.Server["sigils"]; s.Enable || len(s.Roots) != 1 {
		t.Errorf("sigils is %+v", s)
	}
	if s := l.Server["x"]; !s.Enable || len(s.Command) != 2 {
		t.Errorf("x is %+v", s)
	}
	if _, ok := DefaultLanguages().Server["gopls"].Settings["staticcheck"]; ok {
		t.Error("the defaults have changed")
	}
	for in, want := range map[string]string{
		"[server.x]\nlanguages = ['go']\n":                     "languages.toml: server.x has no command",
		"[server.x]\ncommand = ['x']\n":                        "languages.toml: server.x has no languages",
		"[server.x]\ncommand = ['x']\nlanguages = ['klingon']": `there is no language "klingon"`,
		"[server.gopls]\n\nroot = ['a']\n":                     "languages.toml:3: no such setting: server.gopls.root",
		"[server.gopls]\ncommand = 'gopls'\n":                  "languages.toml:2: ",
	} {
		if l, err := load(in); err == nil || !strings.Contains(err.Error(), want) || !reflect.DeepEqual(l, DefaultLanguages()) {
			t.Errorf("%q gives %v, want %s", in, err, want)
		}
	}
}

func TestUpdateLanguages(t *testing.T) {
	dir := t.TempDir()
	if u, err := Update(dir, "languages.toml"); err != nil || !u.Created {
		t.Fatalf("there is %+v, %v", u, err)
	}
	if l, err := LoadLanguages(dir); err != nil || !reflect.DeepEqual(l, DefaultLanguages()) {
		t.Errorf("the file gives %+v, %v", l, err)
	}
	path := filepath.Join(dir, "languages.toml")
	in := "[server.gopls]\nenable = false # not now\n\n[server.gopls.settings]\nstaticcheck = true\n"
	if err := os.WriteFile(path, []byte(in), 0o644); err != nil {
		t.Fatal(err)
	}
	u, err := Update(dir, "languages.toml")
	if err != nil || len(u.Added)+len(u.NotAdded) > 0 || len(u.Unknown) > 0 || u.Invalid != nil {
		t.Errorf("there is %+v, %v", u, err)
	}
	l, err := LoadLanguages(dir)
	if s := l.Server["gopls"]; err != nil || s.Enable || s.Settings["staticcheck"] != true {
		t.Errorf("gopls is %+v, %v", s, err)
	}
	if data, _ := os.ReadFile(path); !isIn(in, string(data)) {
		t.Errorf("something is lost in\n%s", data)
	}
}

// What one sets for a language goes with what heka has for it, by whatever name.
func TestLanguageNames(t *testing.T) {
	for _, name := range []string{"go", "golang", "Go"} {
		l, err := parseLanguages([]byte("[language." + name + "]\norganise-imports = true\n"))
		if s := l.Language["go"]; err != nil || !s.FormatOnSave || !s.OrganiseImports || len(l.Language) != len(DefaultLanguages().Language) {
			t.Errorf("with settings for %s there is %+v, %v", name, l.Language, err)
		}
	}
	for in, want := range map[string]string{
		"[language.golang]\n[language.go]\n":            "language.go and language.golang are the same language",
		"[language.golang]\nformatter = ['']\n":         "language.golang.formatter has no program",
		"[language.golang]\norganize-imports = true\n":  "2: no such setting: language.golang.organize-imports",
		"[language.klingon]\norganise-imports = true\n": "language.klingon: there is no such language",
	} {
		if _, err := parseLanguages([]byte(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q gives %v, want %s", in, err, want)
		}
	}
}

// What one sets for a server goes with what heka has for it.
func TestServerSettings(t *testing.T) {
	l, err := parseLanguages([]byte("[server.gopls.settings]\nstaticcheck = true\n[server.gopls.settings.hints]\nparameterNames = false\n"))
	if err != nil {
		t.Fatal(err)
	}
	s := l.Server["gopls"].Settings
	hints, _ := s["hints"].(map[string]any)
	if s["staticcheck"] != true || s["semanticTokens"] != true || hints["parameterNames"] != false || hints["constantValues"] != true {
		t.Errorf("there is %v", s)
	}
}

func TestKnownServers(t *testing.T) {
	all := DefaultLanguages()
	if err := all.check(); err != nil {
		t.Fatal(err)
	}
	for name, s := range all.Server {
		if !s.Known || !s.Enable {
			t.Errorf("%s is %+v", name, s)
		}
	}
	l, err := parseLanguages([]byte("[server.clangd]\nenable = false\n"))
	if s := l.Server["clangd"]; err != nil || s.Enable || s.Known || len(s.Languages) != 2 || !l.Server["zls"].Known {
		t.Errorf("clangd is %+v, %v", s, err)
	}
}

// The file that people get changes nothing, and what it has for examples is right.
func TestLanguageExamples(t *testing.T) {
	l, err := parseLanguages(languagesFile)
	if err != nil || !reflect.DeepEqual(l, DefaultLanguages()) {
		t.Errorf("the file as it is gives %+v, %v", l, err)
	}
	var used []string
	for line := range strings.Lines(string(languagesFile)) {
		if line = strings.TrimPrefix(line, "# "); strings.HasPrefix(line, "[") || setter.MatchString(line) {
			used = append(used, line)
		}
	}
	l, err = parseLanguages([]byte(strings.Join(used, "")))
	if err != nil {
		t.Fatal(err)
	}
	if l.Server["clangd"].Enable || l.Server["gopls"].Settings["staticcheck"] != true || len(l.Server["my-server"].Command) != 2 || len(l.Language["python"].Formatter) != 3 {
		t.Errorf("the examples give %+v", l)
	}
}
