package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

func TestSetup(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "heka")
	path, err := Setup(dir, "config.toml")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Load(dir); err != nil || !reflect.DeepEqual(got, Default()) {
		t.Errorf("the file gives %+v %v, want the defaults", got, err)
	}
	if err := os.WriteFile(path, []byte("theme = 'mine'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Setup(dir, "config.toml"); err == nil {
		t.Error("no error though the file exists")
	}
	if data, _ := os.ReadFile(path); string(data) != "theme = 'mine'\n" {
		t.Errorf("the file was changed to %q", data)
	}
}

// Every setting must be in the file, also those that are off by default.
func TestSetupHasEverySetting(t *testing.T) {
	var has map[string]any
	if err := toml.Unmarshal(defaultFile, &has); err != nil {
		t.Fatal(err)
	}
	var look func(path string, v reflect.Type, has map[string]any)
	look = func(path string, v reflect.Type, has map[string]any) {
		for i := range v.NumField() {
			name := v.Field(i).Tag.Get("toml")
			value, ok := has[name]
			if !ok {
				t.Errorf("%s%s is not in the file", path, name)
			}
			if v.Field(i).Type.Kind() == reflect.Map {
				continue // the names in it are the user's
			}
			if table, ok := value.(map[string]any); ok {
				look(path+name+".", v.Field(i).Type, table)
			}
		}
	}
	look("", reflect.TypeFor[Config](), has)

	git, _ := find(has, "editor.git.aliases")
	for name, command := range defaultAliases() {
		if git[name] != command {
			t.Errorf("the alias %s is %v in the file, and %s without", name, git[name], command)
		}
	}
	if len(git) != len(defaultAliases()) {
		t.Errorf("there are %d aliases in the file, and %d without", len(git), len(defaultAliases()))
	}
}
