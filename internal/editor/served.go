package editor

import (
	"maps"
	"slices"
)

// serverCommands has what a language server has to provide for each command that does nothing
// without one, or "" if any server will do. These are among the hints for keys only while there
// is such a server, and in the palette always, which says so.
var serverCommands = map[string]string{
	"goto_definition":              "definition",
	"goto_declaration":             "declaration",
	"goto_type_definition":         "typeDefinition",
	"goto_implementation":          "implementation",
	"goto_references":              "references",
	"hover":                        "hover",
	"symbol_picker":                "documentSymbol",
	"workspace_symbol_picker":      "workspaceSymbol",
	"select_uses":                  "documentHighlight",
	"write_colour":                 "color",
	"callers":                      "callHierarchy",
	"calls":                        "callHierarchy",
	"supertypes":                   "typeHierarchy",
	"subtypes":                     "typeHierarchy",
	"rename_symbol":                "rename",
	"code_action":                  "codeAction",
	"accept_inlay_hints":           "inlayHint",
	"goto_hint":                    "inlayHint",
	"goto_next_diagnostic":         "",
	"goto_prev_diagnostic":         "",
	"goto_first_diagnostic":        "",
	"goto_last_diagnostic":         "",
	"goto_related":                 "",
	"diagnostics_picker":           "",
	"workspace_diagnostics_picker": "",
}

const needsServer = " (needs a language server)"

// needs returns what to add to what the palette says of a command, or of one that is typed.
func needs(command string) string {
	if _, ok := serverCommands[command]; ok {
		return needsServer
	}
	switch command {
	case ":organise-imports", ":toggle-inlay-hints":
		return needsServer
	case "format_selections", ":format":
		return " (needs a language server or a formatter)"
	}
	return ""
}

// served reports whether a server that is running can do something for the document. A method
// of "" is for what all of them do.
func (d *Document) served(method string) bool {
	return slices.ContainsFunc(d.servers, func(s *server) bool { return s.provides(method) })
}

func (s *server) provides(method string) bool {
	return s.client != nil && s.ready && (method == "" || s.client.Provides(method+"Provider"))
}

// offers reports whether a command is worth a line among the hints for keys.
func (e *Editor) offers(command string) bool {
	if command == "workspace_diagnostics_picker" { // which is for the files of all servers
		return slices.ContainsFunc(slices.Collect(maps.Values(e.servers.running)), func(s *server) bool { return s.provides("") })
	}
	if method, ok := serverCommands[command]; ok && !e.view.doc.served(method) {
		return false
	}
	return e.view.offers(command)
}

// nothing says that a command which goes by what a server told has nothing to go by, or that
// there is no such server.
func (e *Editor) nothing(command, what, said string) {
	if !e.offers(command) {
		if _, err := e.serverFor(serverCommands[command], what); err != nil {
			e.fail(err)
			return
		}
	}
	e.miss("%s", said)
}
