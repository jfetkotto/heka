package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSetup(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "heka")
	path, err := Setup(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Load(dir); err != nil || !reflect.DeepEqual(got, Default()) {
		t.Errorf("the file gives %+v %v, want the defaults", got, err)
	}
	if err := os.WriteFile(path, []byte("theme = 'mine'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Setup(dir); err == nil {
		t.Error("no error though the file exists")
	}
	if data, _ := os.ReadFile(path); string(data) != "theme = 'mine'\n" {
		t.Errorf("the file was changed to %q", data)
	}
}

// Every setting must be in the file. Reading it over settings that are all
// zero shows any that is missing, as no default is zero.
func TestSetupHasEverySetting(t *testing.T) {
	var c Config
	if err := decode(defaultFile, &c); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c, Default()) {
		t.Errorf("got %+v, want %+v", c, Default())
	}
}
