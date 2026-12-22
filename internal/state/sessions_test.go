package state

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func sessionNames(list []*Session) string {
	var out []string
	for _, x := range list {
		name := x.Name
		if name == "" {
			name = "last"
		}
		if x.Before {
			name = "before"
		}
		if x.Here {
			name += "*"
		}
		out = append(out, name+":"+filepath.Base(x.Files[0].Path))
	}
	return strings.Join(out, " ")
}

func TestSessions(t *testing.T) {
	dir := t.TempDir()
	a, b := t.TempDir(), t.TempDir()
	s := Open(dir)
	defer s.Close()
	at := time.Unix(1000, 0)
	make := func(name, root, file string) *Session {
		at = at.Add(time.Minute)
		v := Spot{Path: "/" + file, Line: 3, Column: 2, Top: 1, Text: "é\t\""}
		return &Session{Name: name, Root: root, Dir: root, Time: at, Files: []Spot{v},
			Layout: &Split{Beside: true, Parts: []*Split{{View: &v}, {Parts: []*Split{{View: &v}, {View: &v}}}}}, Focus: 2}
	}
	one := make("", a, "one")
	s.SaveSession(one, true)
	list := s.Sessions(a)
	if len(list) != 1 || !list[0].Here || len(list[0].Layout.Views()) != 3 {
		t.Fatalf("there are %v", sessionNames(list))
	}
	got := *list[0]
	got.Here, got.Time = false, one.Time
	if !reflect.DeepEqual(&got, one) {
		t.Errorf("%+v came back as %+v", one, got)
	}
	s.SaveSession(make("", a, "two"), true)
	s.SaveSession(make("", a, "three"), false)
	s.SaveSession(make("foo", a, "foo"), false)
	s.SaveSession(make("bar", b, "bar"), true)
	s.SaveSession(make("", b, "other"), true)
	if got, want := sessionNames(s.Sessions(a)), "foo*:foo last*:three before*:one bar:bar"; got != want {
		t.Errorf("there are %s, want %s", got, want)
	}
	// By another name for the directory.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(a, link); err != nil {
		t.Fatal(err)
	}
	if got := sessionNames(s.Sessions(link)); !strings.HasPrefix(got, "foo* foo") && !strings.HasPrefix(got, "foo*:foo last*") {
		t.Errorf("through a link there are %s", got)
	}
	// What is damaged is as if it was not there, and what is unknown does not matter.
	named := filepath.Join(dir, "projects", "named")
	os.WriteFile(filepath.Join(named, "foo"), []byte("{"), 0o600)
	os.WriteFile(filepath.Join(named, "new"), []byte(`{"Name":"new","Root":"/r","Else":1,"Files":[{"Path":"/new"}]}`), 0o600)
	if got, want := sessionNames(s.Sessions(b)), "bar*:bar last*:other new:new"; got != want {
		t.Errorf("there are %s, want %s", got, want)
	}
	s.RemoveSession(&Session{Name: "bar"})
	s.RemoveSession(&Session{Name: "bar"})
	if got := sessionNames(s.Sessions(b)); strings.Contains(got, "bar") {
		t.Errorf("it is not removed: %s", got)
	}
	for _, name := range []string{"new"} {
		if info, err := os.Stat(filepath.Join(named, name)); err != nil || info.Mode().Perm() != 0o600 {
			t.Error("others can read it")
		}
	}
	if err := s.Err(); err != nil {
		t.Error(err)
	}
}

func TestPruneSessions(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	s := Open(dir)
	for _, name := range []string{"", "foo"} {
		s.SaveSession(&Session{Name: name, Root: root, Files: []Spot{{Path: "/a"}}}, false)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-keepFor - time.Hour)
	for _, path := range []string{"projects/named/foo", "projects/named", "projects/" + key(root)} {
		if err := os.Chtimes(filepath.Join(dir, path), old, old); err != nil {
			t.Fatal(err)
		}
	}
	s = Open(dir)
	defer s.Close()
	if got := sessionNames(s.Sessions(root)); got != "foo*:a" {
		t.Errorf("there are %s", got)
	}
}

func TestCheckSessionName(t *testing.T) {
	for name, ok := range map[string]bool{
		"foo": true, "axi-bug_2.1": true, "2": true, "_": true,
		"": false, "add": false, "rm": false, "list": false, "..": false, ".x": false, "-x": false, "a/b": false, "a b": false, "é": false,
		strings.Repeat("x", 100): true, strings.Repeat("x", 101): false,
	} {
		if err := CheckSessionName(name); (err == nil) != ok {
			t.Errorf("%q gives %v", name, err)
		}
	}
}
