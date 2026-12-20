package editor

import "testing"

func TestGlobalSearch(t *testing.T) {
	f := func(t *testing.T) {
		project(t, "a=one\n  two one\nthree\n", "b/c=x one y\n", "d=none here\n")
		e := newTest(t, "#[x|]#")
		e.Resize(100, 20)
		if err := e.Open("d"); err != nil {
			t.Fatal(err)
		}
		feed(t, e, "%cfirst<ret>done One<esc>")
		for _, c := range []struct{ keys, rows, note string }{
			{"<space>/", "", ""},
			{"one", ">onea:1 two onea:2 x one yb/c:1 done Oned:2", ""},
			{"<down><down>", "onea:1 two onea:2 >x one yb/c:1 done Oned:2", ""},
			{"$", ">onea:1 two onea:2 done Oned:2", ""},
			{"(", "", "missing closing ): `(?im)one$(`"},
			{"<C-u>One", ">done Oned:2", ""},
			{"<C-u>here", "", ""},
			{"<C-u>two", ">two onea:2", ""},
		} {
			feed(t, e, c.keys)
			arrive(t, e)
			if got := rows(e); got != c.rows || e.picker.Note() != c.note {
				t.Errorf("%s gives %q (%s), want %q (%s)", c.keys, got, e.picker.Note(), c.rows, c.note)
			}
		}
		v, _ := e.picker.Preview()
		if r := v.sel.Primary(); v.doc.text.Text(r.From(), r.To()) != "two" {
			t.Errorf("the preview selects %v", r)
		}
		feed(t, e, "<C-u>one")
		arrive(t, e)
		feed(t, e, "<ret>n")
		if got := shown(e); got != "one\n  two #[one|]#\nthree\n" {
			t.Errorf("after n there is %q", got)
		}

		// What was found for less than is typed now is not what is asked for.
		feed(t, e, "<space>/one")
		arrive(t, e)
		feed(t, e, "x<ret>")
		if e.picker == nil {
			t.Error("it opened a result of an old search")
		}
		feed(t, e, "<esc>")

		feed(t, e, "Q<space>/x one")
		arrive(t, e)
		feed(t, e, "<ret>Q")
		if err := e.Open("a"); err != nil {
			t.Fatal(err)
		}
		feed(t, e, "q")
		if got := e.view.doc.Name(); got != "b/c" {
			t.Errorf("the macro opens %s", got)
		}
	}
	t.Run("rg", f)
	t.Run("without", func(t *testing.T) { t.Setenv("PATH", ""); f(t) })
}
