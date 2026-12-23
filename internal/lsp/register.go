package lsp

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jfetkotto/heka/internal/glob"
)

// registration is something that a server said only later that it can do.
type registration struct {
	ID      string          `json:"id"`
	Method  string          `json:"method"`
	Options json.RawMessage `json:"registerOptions"`
}

// providers has the capability for each method that does not go by its own name.
var providers = map[string]string{
	"textDocument/formatting":           "documentFormattingProvider",
	"textDocument/rangeFormatting":      "documentRangeFormattingProvider",
	"textDocument/onTypeFormatting":     "documentOnTypeFormattingProvider",
	"textDocument/documentColor":        "colorProvider",
	"textDocument/prepareCallHierarchy": "callHierarchyProvider",
	"textDocument/prepareTypeHierarchy": "typeHierarchyProvider",
	"workspace/symbol":                  "workspaceSymbolProvider",
}

func providerOf(method string) string {
	if name := providers[method]; name != "" {
		return name
	}
	return method[strings.IndexByte(method, '/')+1:] + "Provider"
}

// is reports whether a registration is for documents that the server is given.
func (r registration) is(languages []string) bool {
	var o struct {
		Selector []struct {
			Language string `json:"language"`
		} `json:"documentSelector"`
	}
	if json.Unmarshal(r.Options, &o) != nil || len(o.Selector) == 0 {
		return true
	}
	for _, f := range o.Selector {
		if f.Language == "" || len(languages) == 0 || slices.ContainsFunc(languages, func(l string) bool { return languageID(l) == f.Language }) {
			return true
		}
	}
	return false
}

// with returns the capabilities along with what was registered.
func (c capabilities) with(all []registration, languages []string) *capabilities {
	c.provides, c.options, c.raw = maps.Clone(c.provides), maps.Clone(c.options), maps.Clone(c.raw)
	for _, r := range all {
		if !r.is(languages) {
			continue
		}
		c.raw[r.Method] = r.Options
		var sync struct {
			Kind *syncKind `json:"syncKind"`
			Text bool      `json:"includeText"`
		}
		_ = json.Unmarshal(r.Options, &sync) // most have none
		switch r.Method {
		case "textDocument/didOpen", "textDocument/didClose":
			c.openClose = true
		case "textDocument/didChange":
			if sync.Kind != nil {
				c.change = *sync.Kind
			}
		case "textDocument/didSave":
			c.save, c.saveText = true, c.saveText || sync.Text
		case "textDocument/willSave":
			c.willSave = true
		case "textDocument/willSaveWaitUntil":
			c.waitSave = true
		default:
			name := providerOf(r.Method)
			c.provides[name], c.raw[name] = true, r.Options
			if name == "diagnosticProvider" {
				c.addPull(r.Options)
			}
			var o featureOptions
			if json.Unmarshal(r.Options, &o) == nil {
				c.options[name] = c.options[name].and(o)
			}
		}
	}
	return &c
}

// register adds to what the server can do, and unregister takes away from it.
func (c *Client) register(params json.RawMessage) error {
	var p struct {
		Registrations []registration `json:"registrations"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return err
	}
	c.changeRegistered(func(all []registration) []registration { return append(all, p.Registrations...) })
	return nil
}

func (c *Client) unregister(params json.RawMessage) error {
	var p struct {
		// It is misspelt in the protocol, and stays so.
		Registrations []registration `json:"unregisterations"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return err
	}
	c.changeRegistered(func(all []registration) []registration {
		return slices.DeleteFunc(all, func(r registration) bool {
			return slices.ContainsFunc(p.Registrations, func(o registration) bool { return o.ID == r.ID })
		})
	})
	return nil
}

func (c *Client) changeRegistered(f func([]registration) []registration) {
	c.capsMu.Lock()
	was := c.can().openClose
	c.registered = f(c.registered)
	known := c.caps != nil
	c.publish()
	is := c.can().openClose
	c.capsMu.Unlock()
	if !known {
		return // it counts once the server has answered, and nobody asks it anything before
	}
	c.watch()
	if c.events.Registered != nil && !c.isStopping() {
		c.events.Registered(!was && is)
	}
}

// takeCapabilities reads the answer to initialize.
func (c *Client) takeCapabilities(result json.RawMessage) error {
	caps, err := parseCapabilities(result)
	if err != nil {
		return err
	}
	c.capsMu.Lock()
	defer c.capsMu.Unlock()
	c.caps = &caps
	c.publish()
	return nil
}

// publish has can return what is known by now. capsMu is held.
func (c *Client) publish() {
	if c.caps != nil {
		c.now.Store(c.caps.with(c.registered, c.server.Languages))
	}
}

// can returns what the server can do as of now.
func (c *Client) can() *capabilities {
	if now := c.now.Load(); now != nil {
		return now
	}
	return &capabilities{}
}

// fileFilter is which files a server wants to hear of.
type fileFilter struct {
	Scheme  string `json:"scheme"`
	Pattern struct {
		Glob    string `json:"glob"`
		Matches string `json:"matches"` // file, folder, or "" for both
		Options struct {
			Fold bool `json:"ignoreCase"`
		} `json:"options"`
	} `json:"pattern"`
}

// WantsFile reports whether the server is to be told of something that is done to
// a file, by the name that this has in the protocol, such as willRename.
func (c *Client) WantsFile(what, path string, isDir bool) bool {
	can := c.can()
	var o struct {
		Filters []fileFilter `json:"filters"`
	}
	for _, raw := range []json.RawMessage{can.files[what], can.raw["workspace/"+what+"Files"]} {
		o.Filters = nil
		if len(raw) == 0 || json.Unmarshal(raw, &o) != nil {
			continue
		}
		for _, f := range o.Filters {
			if f.Scheme != "" && f.Scheme != "file" || f.Pattern.Matches == "file" && isDir || f.Pattern.Matches == "folder" && !isDir {
				continue
			}
			re, err := glob.Compile(f.Pattern.Glob, f.Pattern.Options.Fold)
			if err != nil {
				c.log.Add(c.server.Name, "%v", err)
				continue
			}
			rel, err := filepath.Rel(c.root, path)
			if re.MatchString(path) || err == nil && re.MatchString(filepath.ToSlash(rel)) {
				return true
			}
		}
	}
	return false
}
