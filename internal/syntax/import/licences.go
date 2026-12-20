package main

// converted are the grammars that are made from the sources Mitos names, by the
// licence that each is under: gotreesitter has none for these languages, or one
// of another version, which the queries do not fit. The licences were read, not
// only looked up, so do that before adding one.
var converted = byLicence(map[string]string{
	"0BSD":                           "elvish gnuplot proverif",
	"Apache-2.0":                     "cairo cel concerto erlang gn goose iex moonbit query quint sway tql yara",
	"Apache-2.0 WITH LLVM-exception": "wast",
	"Artistic-2.0":                   "pod",
	"BSD-2-Clause":                   "slisp",
	"BSD-3-Clause":                   "hoon",
	"CC0-1.0":                        "metamath ssh_client_config",
	"ISC":                            "robot sudoers",
	"MIT": "alloy amber basic batch c3 caddyfile chuck clarity cpon csv cython d2 dbml debian diff doxyfile dtd dunstrc edoc eiffel " +
		"embedded-perl esdl fga flatbuffers freebasic gemini gherkin ghostty gitattributes glimmer glimmer-javascript " +
		"glimmer-typescript go-format-string gosum gotmpl gowork gpr gren haskell-literate haskell-persistent hdl heex hocon htmldjango " +
		"jjdescription jjrevset jjtemplate just kcl kdl klog koka koto latex ld ldif lean llvm-mir log lua-format-string luap luau mail " +
		"markdoc move nasm nearley ocaml-interface ohm opencl openscad p pem penrose pest php-only picat po ponylang proto prql ptx " +
		"qmljs rego ripple robots-txt roc rpmspec rshtml rust-format-args scfg sgf shellcheckrc slang slint smali sml snakemake " +
		"sourcepawn spade spicedb sql strace strictdoc svelte t32 tablegen tact task tera tolk typespec ungrammar unison uxntal varlink " +
		"vento vhs vim vue werk wikitext wit xit xml xtc xwiki",
	"MIT OR Apache-2.0": "structurizr styx wesl",
	"MPL-2.0":           "ink inko",
	"Unlicense":         "hosts passwd",
})

// refused are the grammars that cannot be in heka, with the reason. Where
// gotreesitter has another grammar for the language, that one is used.
var refused = map[string]string{
	"blueprint": "GPL", "gas": "GPL", "hare": "GPL", "jinja2": "GPL", "nginx": "GPL", "drools": "AGPL", "prolog": "AGPL", "vala": "LGPL", "wren": "LGPL",
	"jq":  "its licence file says BSD and its package GPL",
	"adl": "no licence", "lpf": "no licence", "supercollider": "no licence",
}

// borrowed are the grammars of which the scanner is that of one of gotreesitter.
var borrowed = map[string]string{"php-only": "php", "ocaml-interface": "ocaml", "qmljs": "typescript", "tablegen": "tablegen"}
