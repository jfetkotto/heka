package editor

import "testing"

func TestToggleWords(t *testing.T) {
	for _, c := range [][3]string{
		{"a = #[t|]#rue;", "<C-a>", "a = false;"},
		{"a = tru#[e|]#;", "<C-a>", "a = false;"},
		{"a = #[t|]#rue;", "<C-a><C-a>", "a = true;"},
		{"a = #[T|]#rue;", "<C-a>", "a = False;"},
		{"a = #[T|]#RUE;", "<C-a>", "a = FALSE;"},
		{"#[o|]#ne", "<C-a>", "two"},
		{"#[o|]#ne", "<C-x>", "three"},
		{"#[o|]#ne", "2<C-a>", "three"},
		{"#[o|]#ne", "4<C-a>", "two"},
		{"#[t|]#rue_x 1", "<C-a>", "true_x 2"}, // only a part of a word
		{"x#[t|]#rue 1", "<C-a>", "xtrue 2"},
		{"#[a|]# true 1", "<C-a>", "a true 2"}, // only under the cursor
		{"a = #[1|]#'b0;", "<C-a>", "a = 1'b1;"},
		{"a = 1'b#[1|]#;", "<C-a>", "a = 1'b0;"},
		{"a = 1#[1|]#'b1;", "<C-a>", "a = 11'b10;"}, // is another number
		{"@(#[p|]#osedge clk)", "<C-a>", "@(negedge clk)"},
		{"#[t|]#rue #(t|)#rue", "<C-a>", "false false"},
		{"#[t|]#r#(u|)#e", "<C-a>", "false"}, // both on one
		{"#[a|]# #(t|)#rue 1", "<C-a>", "a false 2"},
		{"#[t|]#rue", "<C-a>u", "true"},
		{"#[t|]#rue\ntrue", "<C-a>j0gh.", "false\nfalse"},
		{"é #[t|]#rue é", "<C-a>", "é false é"},
		{"a = tru#[e|]#; b = 1", "<C-a><C-a>", "a = true; b = 1"}, // it stays on the word
		{"не#[т|]# 1", "<C-a><C-a><C-a>", "да 1"},
	} {
		e := newTest(t, c[0])
		e.options.ToggleWords = [][]string{{"true", "false"}, {"one", "two", "three"}, {"1'b0", "1'b1"}, {"posedge", "negedge"}, {"да", "нет"}}
		feed(t, e, c[1])
		if got := e.view.doc.text.String(); got != c[2] {
			t.Errorf("%q, %s gives %q, want %q", c[0], c[1], got, c[2])
		}
	}
	e := newTest(t, "#[a|]#")
	feed(t, e, "<C-a>")
	wantStatus(t, e, "there is no number here, nor a word to toggle")
}
