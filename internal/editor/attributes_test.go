//go:build darwin || linux

package editor

import (
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

// accessList returns one as Linux keeps it: the owner may write, and one more user, the group
// and nobody else may read.
func accessList() string {
	b := binary.LittleEndian.AppendUint32(nil, 2)
	for _, x := range []struct {
		tag, may uint16
		id       uint32
	}{{0x01, 6, 1<<32 - 1}, {0x02, 4, 12345}, {0x04, 4, 1<<32 - 1}, {0x10, 4, 1<<32 - 1}, {0x20, 0, 1<<32 - 1}} {
		b = binary.LittleEndian.AppendUint16(b, x.tag)
		b = binary.LittleEndian.AppendUint16(b, x.may)
		b = binary.LittleEndian.AppendUint32(b, x.id)
	}
	return string(b)
}

const (
	listOfFile = "system.posix_acl_access"
	listForNew = "system.posix_acl_default"
)

func setAttribute(t *testing.T, path, name, value string) {
	t.Helper()
	if err := unix.Setxattr(path, name, []byte(value), 0); err != nil {
		t.Skipf("%s cannot be set here: %v", name, err)
	}
}

// What is attached to a file is there after it was written, and who may read it as well.
func TestSaveKeepsAttributes(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "a", "one\n", 0o640)
	want := map[string]string{"user.note": "kept\x00\xff", "user.empty": ""}
	if runtime.GOOS == "linux" {
		want[listOfFile] = accessList()
	} else if out, err := exec.Command("chmod", "+a", "everyone allow read", "a").CombinedOutput(); err != nil {
		t.Skipf("%v: %s", err, out)
	}
	for name, value := range want {
		setAttribute(t, "a", name, value)
	}
	held, err := os.Open("a") // or another file could get its number once it is gone
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	before, err := held.Stat()
	if err != nil {
		t.Fatal(err)
	}
	e := openTest(t, "a")
	feed(t, e, "ix<esc>:w<ret>ix<esc>:w<ret>")
	wantFile(t, "a", "xxone\n")
	for name, value := range want {
		if got, err := attribute("a", name); err != nil || string(got) != value {
			t.Errorf("%s is %q: %v", name, got, err)
		}
	}
	after, err := os.Stat("a")
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(before, after) || after.Mode() != before.Mode() {
		t.Errorf("it is %v and was %v, and it was written in place: %v", after.Mode(), before.Mode(), os.SameFile(before, after))
	}
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("ls", "-le", "a").CombinedOutput(); err != nil || strings.Count(string(out), "everyone") != 1 {
			t.Errorf("%v: %s", err, out)
		}
	}
	if files, _ := os.ReadDir("."); len(files) != 1 {
		t.Errorf("there are %d files left", len(files))
	}
}

// The other way is for file systems that have no clones, and for Linux.
func TestCopyAttributes(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "a", "one\n", 0o644)
	setAttribute(t, "a", "user.note", "of a")
	setAttribute(t, "a", "user.same", "same")
	writeTestFile(t, "b", "", 0o600)
	setAttribute(t, "b", "user.note", "of b")
	setAttribute(t, "b", "user.same", "same")
	f, err := os.OpenFile("b", os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := copyAttributes("a", f); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"user.note": "of a", "user.same": "same"} {
		if got, err := attribute("b", name); err != nil || string(got) != want {
			t.Errorf("%s is %q: %v", name, got, err)
		}
	}
	if err := copyAttributes("none", f); err == nil {
		t.Error("there is nothing to copy from, and no error")
	}
}

// A directory can have a list that all new files get, which is not for those that do not have it.
func TestSaveWithListOfDirectory(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("it is a thing of Linux")
	}
	t.Chdir(t.TempDir())
	writeTestFile(t, "a", "one\n", 0o600)
	setAttribute(t, ".", listForNew, accessList())
	e := openTest(t, "a")
	feed(t, e, "ix<esc>:w<ret>")
	wantFile(t, "a", "xone\n")
	if b, err := attribute("a", listOfFile); !errors.Is(err, unix.ENODATA) {
		t.Errorf("it has the list %q: %v", b, err)
	}
	if info, err := os.Stat("a"); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode is %v: %v", info.Mode(), err)
	}
}

// A file of another group than its directory has keeps that, and no copy is made that the group of
// the directory could read.
func TestSaveKeepsGroup(t *testing.T) {
	groups, err := os.Getgroups()
	if err != nil {
		t.Skip(err)
	}
	t.Chdir(t.TempDir())
	groupOf := func(path string) uint32 {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return info.Sys().(*syscall.Stat_t).Gid
	}
	writeTestFile(t, "a", "one\n", 0o640)
	other := -1
	for _, g := range groups {
		// Some disks take any owner and keep none.
		if uint32(g) != groupOf(".") && os.Chown("a", -1, g) == nil && groupOf("a") == uint32(g) {
			other = g
			break
		}
	}
	if other < 0 {
		t.Skip("there is no other group")
	}
	info, err := os.Stat("a")
	if err != nil {
		t.Fatal(err)
	}
	if f, err := emptyClone("a", info); err == nil {
		f.Close()
		t.Error("the group of the directory could read a clone")
	}
	e := openTest(t, "a")
	feed(t, e, "ix<esc>:w<ret>")
	wantFile(t, "a", "xone\n")
	if g := groupOf("a"); g != uint32(other) {
		t.Errorf("the group is %d, want %d", g, other)
	}
	if info, err := os.Stat("a"); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("mode is %v: %v", info.Mode(), err)
	}
}
