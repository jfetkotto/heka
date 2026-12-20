package git

import "os"

// Started forgets what git tells the programs that it starts, such as a difftool. It says
// which repository it is in, and by that any other file, like the copies that it makes
// for those, would be taken for one of the repository with the same name.
func Started() {
	_, tool := os.LookupEnv("GIT_PREFIX")
	_, diff := os.LookupEnv("GIT_DIFF_PATH_COUNTER")
	if !tool && !diff {
		return // the user has set them, and will know why
	}
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_PREFIX", "GIT_EXTERNAL_DIFF", "GIT_PAGER", "GIT_DIFF_PATH_COUNTER", "GIT_DIFF_PATH_TOTAL"} {
		os.Unsetenv(name)
	}
}
