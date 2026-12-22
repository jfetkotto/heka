package editor

import (
	"path/filepath"
	"strings"

	"github.com/jfetkotto/heka/internal/syntax"
)

// icon is a symbol for a kind of file, from Nerd Fonts 3, and the scope that has its colour.
// The scopes are those of code, for the colours to be of the theme.
type icon struct{ symbol, scope string }

const (
	folderIcon     = "\uf07b"
	openFolderIcon = "\uf07c"
)

var (
	fileIcon    = icon{"\uf15b", "comment"}
	linkIcon    = icon{"\uf481", "comment"}
	textIcon    = icon{"\uf15c", "comment"}
	gitIcon     = icon{"\ue702", "keyword"}
	goIcon      = icon{"\ue627", "function"}
	configIcon  = icon{"\ue615", "constant"}
	shellIcon   = icon{"\ue795", "string"}
	lockIcon    = icon{"\uf023", "comment"}
	dockerIcon  = icon{"\uf308", "function"}
	cmakeIcon   = icon{"\ue794", "keyword"}
	chipIcon    = icon{"\U000f035b", "type"}
	cIcon       = icon{"\ue61e", "function"}
	cppIcon     = icon{"\ue61d", "function"}
	jsIcon      = icon{"\ue60c", "constant"}
	reactIcon   = icon{"\ue7ba", "function"}
	htmlIcon    = icon{"\ue736", "string"}
	jsonIcon    = icon{"\ue60b", "constant"}
	bookIcon    = icon{"\uf02d", "comment"}
	imageIcon   = icon{"\uf1c5", "string"}
	soundIcon   = icon{"\uf1c7", "string"}
	videoIcon   = icon{"\uf1c8", "string"}
	archiveIcon = icon{"\uf1c6", "constant"}
	fontIcon    = icon{"\uf031", "comment"}
	binaryIcon  = icon{"\uf471", "comment"}
	dataIcon    = icon{"\uf1c0", "constant"}
	codeIcon    = icon{"\uf1c9", "function"} // for a language without one of its own
)

// iconsByName are for files whose whole name says more than how it ends, in lower case.
var iconsByName = map[string]icon{
	"go.mod": goIcon, "go.sum": goIcon, "go.work": goIcon, "go.work.sum": goIcon,
	"cmakelists.txt": cmakeIcon, "package.json": {"\ue718", "string"},
	"docker-compose.yml": dockerIcon, "docker-compose.yaml": dockerIcon, "compose.yml": dockerIcon, "compose.yaml": dockerIcon,
	"license": bookIcon, "license.md": bookIcon, "license.txt": bookIcon, "copying": bookIcon, "licence": bookIcon,
	".gitignore": gitIcon, ".gitattributes": gitIcon, ".gitmodules": gitIcon, ".gitkeep": gitIcon,
}

// iconsByEnding are for files that heka has no language for, or where that says less.
var iconsByEnding = map[string]icon{
	".txt": textIcon, ".log": textIcon, ".rpt": textIcon, ".lock": lockIcon,
	".pdf": {"\uf1c1", "keyword"},
	".png": imageIcon, ".jpg": imageIcon, ".jpeg": imageIcon, ".gif": imageIcon, ".svg": imageIcon, ".webp": imageIcon, ".bmp": imageIcon, ".ico": imageIcon, ".tif": imageIcon, ".tiff": imageIcon,
	".mp3": soundIcon, ".wav": soundIcon, ".flac": soundIcon, ".ogg": soundIcon,
	".mp4": videoIcon, ".mov": videoIcon, ".mkv": videoIcon, ".webm": videoIcon, ".avi": videoIcon,
	".zip": archiveIcon, ".gz": archiveIcon, ".tgz": archiveIcon, ".xz": archiveIcon, ".bz2": archiveIcon, ".zst": archiveIcon, ".tar": archiveIcon, ".7z": archiveIcon, ".rar": archiveIcon, ".jar": archiveIcon,
	".ttf": fontIcon, ".otf": fontIcon, ".woff": fontIcon, ".woff2": fontIcon,
	".o": binaryIcon, ".a": binaryIcon, ".so": binaryIcon, ".dylib": binaryIcon, ".dll": binaryIcon, ".exe": binaryIcon, ".bin": binaryIcon, ".hex": binaryIcon,
	".db": dataIcon, ".sqlite": dataIcon, ".sqlite3": dataIcon,
	// What simulators and tools for chips write.
	".vcd": chipIcon, ".fst": chipIcon, ".fsdb": chipIcon, ".lef": chipIcon, ".def": chipIcon, ".lib": chipIcon, ".gds": chipIcon, ".sdf": chipIcon,
}

// iconsByLanguage are for the languages by their name in internal/syntax.
var iconsByLanguage = map[string]icon{
	"go": goIcon, "gomod": goIcon, "gowork": goIcon, "gosum": goIcon, "gotmpl": goIcon,
	"systemverilog": chipIcon, "vhdl": chipIcon, "hdl": chipIcon, "llvm": chipIcon, "tablegen": chipIcon,
	"c": cIcon, "cpp": cppIcon, "c-sharp": {"\U000f031b", "function"}, "rust": {"\ue7a8", "constant"}, "zig": {"\ue6a9", "constant"},
	"python": {"\ue606", "constant"}, "cython": {"\ue606", "constant"}, "ruby": {"\ue791", "keyword"}, "perl": {"\ue769", "function"}, "lua": {"\ue620", "function"}, "luau": {"\ue620", "function"},
	"php": {"\ue608", "type"}, "java": {"\ue738", "keyword"}, "kotlin": {"\ue634", "type"}, "scala": {"\ue737", "keyword"}, "swift": {"\ue755", "constant"}, "dart": {"\ue798", "function"},
	"haskell": {"\ue777", "type"}, "ocaml": {"\ue67a", "constant"}, "ocaml-interface": {"\ue67a", "constant"}, "elixir": {"\ue62d", "type"}, "erlang": {"\ue7b1", "keyword"}, "clojure": {"\ue768", "string"},
	"julia": {"\ue624", "type"}, "r": {"\U000f07d4", "function"}, "tcl": {"\U000f06d3", "string"}, "nix": {"\uf313", "function"}, "vim": {"\ue62b", "string"},
	"javascript": jsIcon, "typescript": {"\ue628", "function"}, "jsx": reactIcon, "tsx": reactIcon, "vue": {"\ue6a0", "string"}, "svelte": {"\ue697", "keyword"},
	"html": htmlIcon, "htmldjango": htmlIcon, "css": {"\ue749", "function"}, "scss": {"\ue603", "keyword"}, "less": {"\ue749", "function"}, "graphql": {"\ue662", "keyword"},
	"json": jsonIcon, "json5": jsonIcon, "jsonnet": jsonIcon, "yaml": {"\ue6a8", "constant"}, "toml": {"\ue6b2", "constant"}, "xml": {"\U000f05c0", "string"},
	"ini": configIcon, "properties": configIcon, "systemd": configIcon, "ssh_client_config": configIcon, "kconfig": configIcon, "hocon": configIcon,
	"bash": shellIcon, "fish": shellIcon, "nu": shellIcon, "elvish": shellIcon, "powershell": shellIcon, "bass": shellIcon,
	"make": {"\ue779", "keyword"}, "just": {"\ue779", "keyword"}, "cmake": cmakeIcon, "dockerfile": dockerIcon, "docker-bake": dockerIcon, "hcl": {"\ue69a", "type"}, "tfvars": {"\ue69a", "type"},
	"git-config": gitIcon, "git-attributes": gitIcon, "git-ignore": gitIcon, "diff": {"\uf440", "string"},
	"markdown": {"\uf48a", "string"}, "rst": textIcon, "org": textIcon, "latex": {"\ue69b", "string"}, "bibtex": {"\ue69b", "string"}, "sql": dataIcon,
}

// icons finds the symbols of files, and keeps them, as the tree is drawn again and again.
type icons map[string]icon

// of returns the icon for the name of a file.
func (known icons) of(name string) icon {
	name = strings.ToLower(name)
	if x, ok := iconsByName[name]; ok {
		return x
	}
	key := name
	if ending := filepath.Ext(name); ending != "" && ending != name {
		if x, ok := iconsByEnding[ending]; ok {
			return x
		}
		key = "x" + ending // there are many files, but few endings
	}
	x, ok := known[key]
	if !ok {
		x = fileIcon
		if l := syntax.Detect(key, ""); l != nil {
			if x, ok = iconsByLanguage[l.Name]; !ok {
				x = codeIcon
			}
		}
		known[key] = x
	}
	return x
}
