package editor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// goIn makes a directory the working directory.
func goIn(dir string) error {
	if err := os.Chdir(dir); err != nil {
		return err
	}
	// Programs that are run go by it, and so does workDir.
	return os.Setenv("PWD", dir)
}

// changeDirectory goes to another directory, as cd does in a shell: home without one, and with
// a - back to the last. All files stay open, and so do the language servers for them. What is
// about the project here goes along: the explorer, the start menu and the last session.
func (e *Editor) changeDirectory(arg string, _ bool) error {
	old, from, err := e.projectHere()
	if err != nil {
		// It can have been deleted, and that is when one has to get out of it.
		old, from = "", ""
	}
	to := e.lastDir
	switch arg {
	case "":
		if to, err = os.UserHomeDir(); err != nil {
			return err
		}
	case "-":
		if to == "" {
			return errors.New("there is no directory to go back to")
		}
	default:
		if to, err = expandPath(arg); err != nil {
			return err
		}
		if !filepath.IsAbs(to) {
			if from == "" {
				return errors.New("the directory here is gone: use a path from the top, or ~")
			}
			// From the path that led here, for .. to leave a link as it does in a shell.
			to = filepath.Join(from, to)
		}
	}
	starting := e.starting()
	if err := goIn(filepath.Clean(to)); err != nil {
		return err
	}
	if from != "" {
		e.lastDir = from
	}
	root, dir, err := e.projectHere()
	if err != nil {
		return err
	}
	switch k := &e.session; {
	case !k.keeps:
	case k.name == "" && k.root != root:
		// The project that is left keeps what was open until now. What the new one had is
		// put aside, as this did not begin from it.
		e.KeepSession()
		*k = keptSession{keeps: true, root: root, dir: dir, aside: true, shape: e.shapeOf()}
	default:
		k.dir = dir
	}
	if root != old {
		err = e.moveExplorer()
		e.lastPicker = nil // it is about the project that was left
	}
	if starting {
		e.ShowStart() // with the sessions of the project here
	}
	e.sayDirectory(root, dir)
	return err
}

// moveExplorer has the explorer show the project that is here now, if it is shown.
func (e *Editor) moveExplorer() error {
	shown, focused := e.side != nil, e.view.isExplorer()
	e.dropExplorer()
	if !shown {
		return nil
	}
	if err := e.showExplorer(); err != nil {
		return err
	}
	if focused {
		e.focus(e.side)
	}
	return nil
}

func (e *Editor) showDirectory(string, bool) error {
	root, dir, err := e.projectHere()
	if err == nil {
		e.sayDirectory(root, dir)
	}
	return err
}

func (e *Editor) sayDirectory(root, dir string) {
	if root == dir {
		e.say("%s", fromHome(dir))
	} else {
		e.say("%s, in the project %s", fromHome(dir), fromHome(root))
	}
}

// onlyDirectories returns those of the names from list that are directories.
func onlyDirectories(names []string) (out []string) {
	for _, n := range names {
		if strings.HasSuffix(n, "/") {
			out = append(out, n)
		}
	}
	return out
}
