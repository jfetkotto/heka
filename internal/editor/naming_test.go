package editor

import (
	"strings"
	"testing"
)

func TestNamingStyles(t *testing.T) {
	for _, c := range []struct{ in, snake, camel, pascal, upper, kebab string }{
		{"read_data", "read_data", "readData", "ReadData", "READ_DATA", "read-data"},
		{"readData", "read_data", "readData", "ReadData", "READ_DATA", "read-data"},
		{"ReadData", "read_data", "readData", "ReadData", "READ_DATA", "read-data"},
		{"READ_DATA", "read_data", "readData", "ReadData", "READ_DATA", "read-data"},
		{"HTTPServer2", "http_server2", "httpServer2", "HttpServer2", "HTTP_SERVER2", "http-server2"},
		{"utf8Decode", "utf8_decode", "utf8Decode", "Utf8Decode", "UTF8_DECODE", "utf8-decode"},
		{"lane_0_1", "lane_0_1", "lane0_1", "Lane0_1", "LANE_0_1", "lane-0-1"},
		{"_privateName_", "_private_name_", "_privateName_", "_PrivateName_", "_PRIVATE_NAME_", "_private-name_"},
		{"x", "x", "x", "X", "X", "x"},
		{"aB", "a_b", "aB", "AB", "A_B", "a-b"},
		{"grösseÄndern", "grösse_ändern", "grösseÄndern", "GrösseÄndern", "GRÖSSE_ÄNDERN", "grösse-ändern"},
		{"__", "__", "__", "__", "__", "__"},
	} {
		for i, want := range []string{c.snake, c.camel, c.pascal, c.upper, c.kebab} {
			if got := namingStyles[i].rename(c.in); got != want {
				t.Errorf("%s in %s is %s, want %s", c.in, namingStyles[i].like, got, want)
			}
		}
	}
}

func TestChangeNaming(t *testing.T) {
	for _, c := range [][3]string{
		{"a = read#[D|]#ata;", "gus", "a = #[r|]#ead_data;"},
		{"#[readData + writeData|]#;", "gus", "#[read_data + write_data|]#;"},
		{"#[|readData + writeData]#;", "guu", "#[|READ_DATA + WRITE_DATA]#;"},
		{"#[r|]#eadData #(w|)#riteData", "gus", "#[r|]#ead_data #(w|)#rite_data"},
		{"#[r|]#ead#(D|)#ata x", "gus", "#[r|]#ead_data x"}, // both on one
		{"#[8'hFF + 4'b0X + 0xAb + aB|]#", "gus", "#[8'hFF + 4'b0X + 0xAb + a_b|]#"},
		{"#['aB'|]#", "gus", "#['a_b'|]#"},
		{"#[`MyMacro $myTask|]#", "gus", "#[`my_macro $my_task|]#"},
		{"#[read-data|]#", "gus", "#[read_data|]#"},
		{"#[aB-cD|]#;", "guc", "#[aBCD|]#;"},
		{"#[aB - cD|]#;", "gus", "#[a_b - c_d|]#;"},
		{"#[r|]#eadData", "gusu", "#[r|]#eadData"},
		{"#[r|]#eadData\nfooBar", "gusj.", "read_data\n#[f|]#oo_bar"},
		{"#[r|]#ead_data", "gus", "#[r|]#ead_data"},
		{"#[r|]#eadData", ":naming snake<ret>", "#[r|]#ead_data"},
		{"#[ |]#aB", "gus", "#[ |]#aB"},
		{"#[readData|]# foo#(b|)#ar aB#(c|)#", "gus", "#[read_data|]# foo#(b|)#ar #(a|)#_bc"}, // foobar has that style
	} {
		e := newTest(t, c[0])
		feed(t, e, c[1])
		if got := shown(e); got != c[2] {
			t.Errorf("%q, %s gives %q, want %q", c[0], c[1], got, c[2])
		}
	}

	e := newTest(t, "#[a|]#B")
	e.options.KeyHints = true
	feed(t, e, "gu")
	if _, hints := e.Hints(); len(hints) != 5 || hints[0] != (Hint{"s", "snake_case"}) {
		t.Errorf("the hints are %v", hints)
	}
	feed(t, e, "z")
	wantError(t, e, "no naming style")
	feed(t, e, ":naming odd<ret>")
	wantError(t, e, "snake, camel, pascal, upper, kebab")
	if got := e.view.doc.text.String(); strings.TrimSpace(got) != "aB" {
		t.Errorf("a mistake changes it to %q", got)
	}
}
