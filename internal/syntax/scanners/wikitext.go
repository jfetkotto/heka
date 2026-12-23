// The scanner of wikitext, a port of src/scanner.c of https://github.com/wikimedia/tree-sitter-wikitext.
// Copyright Santhosh Thottingal <santhosh.thottingal@gmail.com> © 2025, MIT License.

package scanners

import (
	"slices"
	"unicode/utf8"
)

func init() { known["wikitext"] = func() scanner { return &wikitextScanner{} } }

// The externals of the grammar.
const (
	wikitextComment = iota
	wikitextInlineTextBase
	wikitextWikiLinkToken
	wikitextMediaLinkToken
	wikitextFileSizeToken
	wikitextFileAlignmentToken
	wikitextFileFormatToken
	wikitextFileLinkToken
	wikitextFileAltToken
	wikitextFileCaptionToken
	wikitextTemplateParamValueMarker
	wikitextTemplateParamNameValueMarker
	wikitextHTMLTagOpenMarker
	wikitextHTMLTagCloseMarker
	wikitextHTMLSelfClosingTagMarker
	wikitextUnorderedListMarker
	wikitextOrderedListMarker
	wikitextTableCellAttributeMarker
	wikitextTableCellPlainMarker
)

// wikitextScanner has whether the last tag closes itself, and the depth of the
// list.
type wikitextScanner struct{ selfClosing, listLevel uint8 }

func (s *wikitextScanner) save(buf []byte) int {
	buf[0], buf[1] = s.selfClosing, s.listLevel
	return 2
}

func (s *wikitextScanner) load(buf []byte) {
	*s = wikitextScanner{}
	if len(buf) >= 2 {
		s.selfClosing, s.listLevel = buf[0], buf[1]
	}
}

func (s *wikitextScanner) scan(l *lexer, valid []bool) (int, bool) {
	if valid[wikitextFileSizeToken] || valid[wikitextFileAlignmentToken] ||
		valid[wikitextFileFormatToken] || valid[wikitextFileLinkToken] ||
		valid[wikitextFileAltToken] || valid[wikitextFileCaptionToken] {
		if token, ok := wikitextFileOption(l, valid); ok {
			return token, true
		}
	}
	if valid[wikitextTemplateParamValueMarker] && valid[wikitextTemplateParamNameValueMarker] {
		l.markEnd()
		if wikitextIsNameValuePair(l) {
			return wikitextTemplateParamNameValueMarker, true
		}
		return wikitextTemplateParamValueMarker, true
	}
	// Markers without width at the start of a table cell say whether it has
	// attributes, before the greedy text token can swallow them.
	if valid[wikitextTableCellAttributeMarker] && valid[wikitextTableCellPlainMarker] {
		l.markEnd()
		if wikitextHasCellAttributes(l) {
			return wikitextTableCellAttributeMarker, true
		}
		return wikitextTableCellPlainMarker, true
	}

	if valid[wikitextHTMLTagOpenMarker] || valid[wikitextHTMLSelfClosingTagMarker] {
		*s = wikitextScanner{}
		if s.isTag(l, false) {
			token := wikitextHTMLTagOpenMarker
			if s.selfClosing == 1 {
				token = wikitextHTMLSelfClosingTagMarker
			}
			*s = wikitextScanner{}
			return token, true
		}
	}
	if valid[wikitextHTMLTagCloseMarker] && s.isTag(l, true) {
		return wikitextHTMLTagCloseMarker, true
	}

	switch l.next() {
	case '[':
		if valid[wikitextMediaLinkToken] || valid[wikitextWikiLinkToken] {
			// The marker of a link has no width.
			l.markEnd()
			if valid[wikitextWikiLinkToken] && wikitextIsLinkOpen(l) {
				l.advance()
				if valid[wikitextMediaLinkToken] && wikitextIsMediaLink(l) {
					return wikitextMediaLinkToken, true
				}
				return wikitextWikiLinkToken, true
			}
			// The bracket is read by now. The grammar finds external links.
			if wikitextURLScheme(l) {
				return 0, false
			}
		}
		// Any other bracket is text.
		return wikitextInlineTextBase, valid[wikitextInlineTextBase] && s.inlineText(l)

	case '*', '#':
		if (valid[wikitextUnorderedListMarker] || valid[wikitextOrderedListMarker]) && l.column() == 0 {
			token, level := 0, 0
			for l.next() == '*' || l.next() == '#' {
				token = wikitextUnorderedListMarker
				if l.next() == '#' {
					token = wikitextOrderedListMarker
				}
				level++
				l.advance()
				l.markEnd()
			}
			s.listLevel = uint8(level)
			return token, true
		}
		// Where it does not mark a list it is text.
		return wikitextInlineTextBase, valid[wikitextInlineTextBase] && s.inlineText(l)

	case '<':
		if valid[wikitextComment] {
			// This reads the < even if there is no comment.
			if wikitextScanComment(l) {
				return wikitextComment, true
			}
		} else if valid[wikitextInlineTextBase] {
			l.advance()
		} else {
			break
		}
		// Tags, even invalid ones, are for the grammar; any other < is text.
		if valid[wikitextInlineTextBase] {
			if after := l.next(); after != '/' && !wikitextIsAlpha(after) {
				l.markEnd()
				s.inlineText(l)
				return wikitextInlineTextBase, true
			}
		}

	default:
		return wikitextInlineTextBase, valid[wikitextInlineTextBase] && s.inlineText(l)
	}
	return 0, false
}

func wikitextIsAlpha(c rune) bool { return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' }
func wikitextIsBlank(c rune) bool { return c == ' ' || c == '\t' }
func wikitextIsSpace(c rune) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

func wikitextReadSpace(l *lexer) {
	for wikitextIsSpace(l.next()) {
		l.advance()
	}
}

// wikitextLower makes an ASCII letter lower case.
func wikitextLower(c rune) byte {
	if 'A' <= c && c <= 'Z' {
		c += 'a' - 'A'
	}
	return byte(c)
}

// wikitextTags are the tags that are allowed, and those of extensions. See
// https://www.mediawiki.org/wiki/Help:HTML_in_wikitext
var wikitextTags = []string{
	"abbr", "b", "bdi", "bdo", "big", "blockquote", "br", "caption", "cite",
	"code", "col", "colgroup", "data", "dd", "del", "dfn", "div", "dl",
	"dt", "em", "h1", "h2", "h3", "h4", "h5", "h6", "hr", "i", "ins", "kbd",
	"li", "link", "mark", "ol", "p", "pre", "q", "rp", "rt", "ruby", "s",
	"samp", "small", "span", "strong", "sub", "sup", "table", "td", "th",
	"time", "tr", "u", "ul", "var", "wbr",
	"center", "font", "rb", "rtc", "strike", "tt",
	"meta",
	"noinclude", "onlyinclude", "includeonly",
	"poem",
	"ref", "references",
}

// wikitextAttributes are those that most tags can have.
var wikitextAttributes = []string{
	"id", "class", "style", "lang", "dir", "title", "tabindex",
	"aria-describedby", "aria-flowto", "aria-hidden", "aria-label",
	"aria-labelledby", "aria-level", "aria-owns", "role",
	"about", "property", "resource", "datatype", "typeof",
	"itemid", "itemprop", "itemref", "itemscope", "itemtype",
}

// wikitextTagAttributes are the others, by tag.
var wikitextTagAttributes = map[string][]string{
	"blockquote": {"cite"},
	"q":          {"cite"},
	"br":         {"clear"},
	"caption":    {"align"},
	"div":        {"align"},
	"p":          {"align"},
	"col":        {"span"},
	"colgroup":   {"span"},
	"data":       {"value"},
	"del":        {"cite", "datetime"},
	"ins":        {"cite", "datetime"},
	"font":       {"color", "size", "face"},
	"h1":         {"align"},
	"h2":         {"align"},
	"h3":         {"align"},
	"h4":         {"align"},
	"h5":         {"align"},
	"h6":         {"align"},
	"hr":         {"width"},
	"pre":        {"width"},
	"li":         {"type", "value"},
	"link":       {"href", "rel"},
	"meta":       {"content"},
	"ol":         {"type", "start", "reversed"},
	"table": {
		"summary", "width", "border", "frame", "rules", "cellspacing",
		"cellpadding", "align", "bgcolor",
	},
	"td":         wikitextCellAttributes,
	"th":         wikitextCellAttributes,
	"time":       {"datetime"},
	"tr":         {"bgcolor", "align", "valign"},
	"ul":         {"type"},
	"ref":        {"name", "group", "follow", "dir", "extends"},
	"references": {"group", "responsive"},
}

var wikitextCellAttributes = []string{
	"abbr", "axis", "headers", "scope", "rowspan", "colspan", "nowrap",
	"width", "height", "bgcolor", "align", "valign",
}

// wikitextScanAttributes reads the attributes of a tag up to its end, and
// reports whether they are allowed.
func wikitextScanAttributes(l *lexer, tag string) bool {
	for l.next() != 0 && l.next() != '>' && l.next() != '/' {
		wikitextReadSpace(l)
		if l.next() == '>' || l.next() == '/' {
			break
		}

		var name []byte
		for c := l.next(); len(name) < 63 &&
			(wikitextIsAlpha(c) || isDigit(c) || c == '-' || c == '_' || c == ':'); c = l.next() {
			name = append(name, wikitextLower(c))
			l.advance()
		}
		if len(name) == 0 || !wikitextIsAlpha(rune(name[0])) {
			return false
		}
		if !slices.Contains(wikitextAttributes, string(name)) &&
			!slices.Contains(wikitextTagAttributes[tag], string(name)) {
			return false
		}

		wikitextReadSpace(l)
		if l.next() != '=' {
			continue
		}
		l.advance()
		wikitextReadSpace(l)
		if quote := l.next(); quote == '"' || quote == '\'' {
			l.advance()
			for l.next() != 0 && l.next() != quote {
				l.advance()
			}
			if l.next() != quote {
				return false
			}
			l.advance()
		} else {
			for l.next() != 0 && !wikitextIsSpace(l.next()) && l.next() != '>' && l.next() != '/' {
				l.advance()
			}
		}
	}
	return true
}

// isTag reads a tag after its < or </, and reports whether it is allowed. The
// token stays empty.
func (s *wikitextScanner) isTag(l *lexer, closing bool) bool {
	l.markEnd()
	for wikitextIsBlank(l.next()) {
		l.advance()
	}
	if !wikitextIsAlpha(l.next()) {
		return false
	}

	var name []byte
	for c := l.next(); len(name) < 31 && (wikitextIsAlpha(c) || isDigit(c) || c == '-'); c = l.next() {
		name = append(name, wikitextLower(c))
		l.advance()
	}
	tag := string(name)
	if !slices.Contains(wikitextTags, tag) {
		return false
	}
	s.selfClosing = 0
	if tag == "br" || tag == "hr" || tag == "meta" {
		s.selfClosing = 1
	}

	wikitextReadSpace(l)
	if !closing && !wikitextScanAttributes(l, tag) {
		return false
	}
	if l.next() == '/' {
		l.advance()
	}
	return l.next() == '>'
}

// wikitextFileOption finds what an option of a file is, the text between two
// pipes in [[File:...|...]]. All in one go, as the lexer cannot go back. What
// is nothing else is a caption, for which the token is empty: the grammar
// parses what is in it.
func wikitextFileOption(l *lexer, valid []bool) (int, bool) {
	l.markEnd()

	// A size: 100px or 100x200px.
	if valid[wikitextFileSizeToken] && isDigit(l.next()) {
		for isDigit(l.next()) {
			l.advance()
		}
		if l.next() == 'x' || l.next() == 'X' {
			l.advance()
			for isDigit(l.next()) {
				l.advance()
			}
		}
		if l.next() == 'p' {
			l.advance()
			if l.next() == 'x' {
				l.advance()
				if wikitextOptionEnds(l) {
					return wikitextFileSizeToken, true
				}
			}
		}
		return wikitextFileCaptionToken, valid[wikitextFileCaptionToken]
	}

	var name []byte
	for len(name) < 15 && 'a' <= l.next() && l.next() <= 'z' {
		name = append(name, byte(l.next()))
		l.advance()
	}
	keyword := string(name)

	if l.next() == '=' {
		if valid[wikitextFileLinkToken] && keyword == "link" {
			l.advance()
			for l.next() != 0 && l.next() != '|' && l.next() != ']' {
				l.advance()
			}
			l.markEnd()
			return wikitextFileLinkToken, true
		}
		if valid[wikitextFileAltToken] && keyword == "alt" {
			l.advance()
			wikitextReadAlt(l)
			l.markEnd()
			return wikitextFileAltToken, true
		}
	}

	switch keyword {
	case "left", "right", "center", "none":
		if valid[wikitextFileAlignmentToken] && wikitextOptionEnds(l) {
			return wikitextFileAlignmentToken, true
		}
	case "thumb", "thumbnail", "frame", "framed", "frameless":
		if valid[wikitextFileFormatToken] && wikitextOptionEnds(l) {
			return wikitextFileFormatToken, true
		}
	}
	return wikitextFileCaptionToken, valid[wikitextFileCaptionToken]
}

// wikitextOptionEnds has the token end if the option does, with the blanks after it. If not, it
// is only the first word of a caption, which C does not see.
func wikitextOptionEnds(l *lexer) bool {
	for isSpace(l.next()) {
		l.advance()
	}
	if c := l.next(); c != 0 && c != '|' && c != ']' {
		return false
	}
	l.markEnd()
	return true
}

// wikitextReadAlt reads an alternative text, in which links do not count.
func wikitextReadAlt(l *lexer) {
	for l.next() != 0 && l.next() != '|' && l.next() != ']' {
		if l.next() != '[' {
			l.advance()
			continue
		}
		l.advance()
		if l.next() != '[' {
			continue
		}
		l.advance()
		for l.next() != 0 && l.next() != ']' {
			l.advance()
		}
		if l.next() == ']' {
			l.advance()
		}
		if l.next() == ']' {
			l.advance()
		}
	}
}

func wikitextScanComment(l *lexer) bool {
	for _, c := range "<!--" {
		if l.next() != c {
			return false
		}
		l.advance()
	}

	dashes := 0
	for l.next() != 0 {
		switch l.next() {
		case '-':
			dashes++
		case '>':
			if dashes >= 2 {
				l.advance()
				l.markEnd()
				return true
			}
			dashes = 0
		default:
			dashes = 0
		}
		l.advance()
	}
	return false
}

// wikitextIsEntity reads from an ampersand, and reports whether it starts an
// entity.
func wikitextIsEntity(l *lexer) bool {
	l.advance()
	is, most := wikitextIsAlpha, 30
	if l.next() == '#' {
		l.advance()
		is, most = isDigit, 5
		if l.next() == 'x' || l.next() == 'X' {
			l.advance()
			is, most = isHex, 6
		}
	}
	n := 0
	for is(l.next()) {
		l.advance()
		n++
	}
	return 0 < n && n <= most && l.next() == ';'
}

// wikitextRun reads all of the same character as the next, and returns how many
// there are.
func wikitextRun(l *lexer) int {
	c, n := l.next(), 0
	for l.next() != 0 && l.next() == c {
		n++
		l.advance()
	}
	return n
}

// wikitextIsHeading reports whether the rest of a line makes it a heading, of
// which the equals signs at the start are read. It never marks the end of the
// token.
func wikitextIsHeading(l *lexer, opening int) bool {
	if l.next() == '\n' || l.next() == 0 {
		return false
	}
	for wikitextIsBlank(l.next()) {
		l.advance()
	}

	hasText := false
	for l.next() != 0 && l.next() != '\n' && l.next() != '=' {
		if !wikitextIsBlank(l.next()) {
			hasText = true
		}
		l.advance()
	}
	if !hasText {
		return false
	}

	for wikitextIsBlank(l.next()) {
		l.advance()
	}
	closing := 0
	for l.next() == '=' {
		closing++
		l.advance()
	}
	if closing > 0 && closing == opening {
		return true
	}
	return closing == 0 && (l.next() == '\n' || l.next() == 0)
}

// wikitextURLScheme reads http:// or https://, but for the last slash.
func wikitextURLScheme(l *lexer) bool {
	for _, c := range "http" {
		if l.next() != c {
			return false
		}
		l.advance()
	}
	if l.next() == 's' {
		l.advance()
	}
	if l.next() != ':' {
		return false
	}
	l.advance()
	if l.next() != '/' {
		return false
	}
	l.advance()
	return l.next() == '/'
}

// inlineText reads text up to the next markup. To see whether a character is
// markup it has to read on, so the end of the token is marked after each that
// is not.
func (s *wikitextScanner) inlineText(l *lexer) bool {
	found := false
	text := func() {
		found = true
		l.markEnd()
	}

	l.markEnd()
	for l.next() != 0 {
		switch l.next() {
		case '[':
			l.advance()
			if l.next() == '[' || wikitextURLScheme(l) {
				return found
			}
			text()
			continue
		case ']':
			l.advance()
			if l.next() == ']' {
				return found
			}
			text()
			continue
		case '{':
			l.advance()
			if l.next() == '{' {
				return found
			}
		}

		// Not part of the above, as what follows a { is looked at here too.
		if l.next() == '}' {
			l.advance()
			if l.next() == '}' {
				return found
			}
		}
		if l.next() == '~' {
			// Signatures.
			if n := wikitextRun(l); 3 <= n && n <= 5 {
				return found
			}
			text()
			continue
		}
		if l.next() == '&' {
			if wikitextIsEntity(l) {
				return found
			}
			text()
			continue
		}
		if l.next() == '\'' {
			// Bold and italic.
			if n := wikitextRun(l); n == 2 || n == 3 || n == 5 {
				return found
			}
			text()
			continue
		}

		column := l.column()
		if l.next() == '=' && column == 0 {
			n := wikitextRun(l)
			l.markEnd()
			// If it is no heading only the equals signs are text: the next
			// scans find what is in the rest.
			return !wikitextIsHeading(l, n)
		}
		if column == 0 {
			switch l.next() {
			case '*', '#', ';', ':', '!':
				return found
			}
		}
		if l.next() == '<' {
			l.advance()
			if c := l.next(); c == '/' || c == '!' || wikitextIsAlpha(c) {
				return found
			}
			text()
			continue
		}
		if l.next() == '|' || l.next() == '\n' {
			return found
		}
		if column == 0 {
			s.listLevel = 0
		}
		l.advance()
		text()
	}
	return found
}

// wikitextIsMediaLink reads a namespace and its colon, after [[, and reports
// whether it is one of files.
func wikitextIsMediaLink(l *lexer) bool {
	var name []byte
	for l.next() != ':' {
		c := l.next()
		switch c {
		case 0, '\n', '[', ']', '|', '{', '}', '#', '<':
			return false
		case '_':
			c = ' '
		}
		if len(name)+4 > 128 {
			return false
		}
		name = utf8.AppendRune(name, c)
		l.advance()
	}
	if len(name) == 0 {
		return false
	}
	if 'a' <= name[0] && name[0] <= 'z' {
		name[0] -= 'a' - 'A'
	}
	if _, ok := slices.BinarySearch(wikitextMediaNamespaces, string(name)); !ok {
		return false
	}
	l.advance()
	return true
}

// wikitextIsLinkOpen reads the first of two brackets.
func wikitextIsLinkOpen(l *lexer) bool {
	if l.next() != '[' {
		return false
	}
	l.advance()
	return l.next() == '['
}

// wikitextIsNameValuePair reports whether a parameter of a template has a name.
func wikitextIsNameValuePair(l *lexer) bool {
	for {
		switch l.next() {
		case '=':
			return true
		case 0, '|', '[', '{', '}', '\n':
			return false
		}
		l.advance()
	}
}

// wikitextHasCellAttributes reports whether a table cell starts with
// attributes: there is an equals sign before a single pipe.
func wikitextHasCellAttributes(l *lexer) bool {
	seenEquals := false
	for {
		switch l.next() {
		case 0, '\n', '{', '[', '}':
			return false
		case '=':
			seenEquals = true
		case '|':
			l.advance()
			return l.next() != '|' && seenEquals
		case '!':
			l.advance()
			if l.next() == '!' {
				return false
			}
			continue
		}
		l.advance()
	}
}

// wikitextMediaNamespaces are the names of the File and Media namespaces in all
// languages of MediaWiki, as in src/namespace_names.h: in the order of their
// bytes, with spaces for underscores, and the first letter in upper case if it
// is ASCII.
var wikitextMediaNamespaces = []string{
	"Aafbeilding",
	"Abruozdielis",
	"Afaylu",
	"Afbeelding",
	"Alat",
	"Alɣagdud",
	"Amóhùnmáwòrán",
	"Anaajaalaa",
	"Apamduööt",
	"Archivi",
	"Archivo",
	"Archivu",
	"Arkivo",
	"Arquivo",
	"Attarong",
	"Attēls",
	"Ayaakuwapülee",
	"Aŭdvidaĵo",
	"Barakas",
	"Barkas",
	"Beeld",
	"Beld",
	"Belld",
	"Berkas",
	"Bestaand",
	"Bestand",
	"Beureukaih",
	"Bhengkek",
	"Bielde",
	"Biidaajimowin-mamizhim",
	"Bild",
	"Bilde",
	"Biliþ",
	"Billede",
	"Bimwesha",
	"Biru' na zayzyuwaw",
	"Biru’ na zayzyuwaw",
	"Bithe",
	"Bondol",
	"Borkas",
	"Chitro",
	"Ciɛl",
	"Coadan",
	"Dadai",
	"Dataja",
	"Datei",
	"Datnyvei",
	"Datoteca",
	"Datoteka",
	"Deem",
	"Delwedd",
	"Dencukaay",
	"Documentu",
	"Dosiero",
	"Dosiye",
	"Dossia",
	"Dosya",
	"Dosye",
	"Duoho biŋ-jie",
	"Duoho daga",
	"Duoro bimbu zie",
	"Duoro kɔre",
	"Dóótäj",
	"Dôdaj",
	"Ewava",
	"Eʼelyaaígíí",
	"Faal",
	"Faali",
	"Fael",
	"Faidhle",
	"Faih",
	"Fail",
	"Faili",
	"Fails",
	"Failu",
	"Fajl",
	"Fasciculus",
	"Fayil",
	"Fayl",
	"Faylo",
	"Faýl",
	"Faịlụ",
	"Feil",
	"Fexeiro",
	"Ficheiro",
	"Ficheru",
	"Fichier",
	"Fichièr",
	"Fichiér",
	"Fichye",
	"Fichyé",
	"Fiché",
	"Figura",
	"Figure",
	"Fiila",
	"Fiileq",
	"Fil",
	"File",
	"Filpeikar",
	"Fishiye",
	"Fisiye",
	"Fisye",
	"Fitxategi",
	"Fitxer",
	"Fix",
	"Fixeru",
	"Fiùra",
	"Fişier",
	"Fișier",
	"Fotografija",
	"Fájl",
	"Fáìlì",
	"Fáílú",
	"Gambar",
	"Gbofa",
	"Gbyagulazhi",
	"Gefre",
	"Gepokan",
	"Grafika",
	"Hình",
	"IMedia",
	"Iinrhatjhi",
	"Ijo",
	"Imachen",
	"Image",
	"Imagem",
	"Imagen",
	"Imagine",
	"Imago",
	"Imahen",
	"Imaj",
	"Imajen",
	"Imajo",
	"Imatge",
	"Imaxe",
	"Imaxen",
	"Imej",
	"Immaggine",
	"Immagina",
	"Immagine",
	"Immàgini",
	"Imàjine",
	"Imådje",
	"Irudi",
	"Isimumathi",
	"Itangazamakuru",
	"Iyeltak",
	"Kanaca",
	"Ka̱zzu nkkang",
	"Kiʻi",
	"Koga",
	"Kuva",
	"Kép",
	"Ladawan",
	"Lahabali kɔligu",
	"Lifayela",
	"Litratu",
	"Liwuram",
	"Lêer",
	"Magod",
	"Mamind",
	"Meadhan",
	"Meanyn",
	"Meddia",
	"Medeja",
	"Medhia",
	"Media",
	"Medie",
	"Medii",
	"Medij",
	"Medija",
	"Mediji",
	"Medio",
	"Medios",
	"Mediu",
	"Medium",
	"Mediya",
	"Medja",
	"Medya",
	"Medėjė",
	"Meedia",
	"Meedije",
	"Meedijum",
	"Meediya",
	"Meediä",
	"Meyti",
	"Meán",
	"Midia",
	"Midiya",
	"Midja",
	"Midya",
	"Miidia",
	"Miidiya",
	"Mitiya",
	"Miðil",
	"Miðill",
	"Mmàggini",
	"Muaba wa malubu",
	"Multimedia",
	"Multimédia",
	"Muî-thé",
	"Muòi-tā̤",
	"Myiti",
	"Mynd",
	"Mèdia",
	"Mèdius",
	"Mèḍia",
	"Médhia",
	"Média",
	"Médiya",
	"Médiá",
	"Médja",
	"Médya",
	"Mìdiyà",
	"Mìidiyà",
	"Mídia",
	"Mûi-thé",
	"Mēdiatl",
	"Mēdijai",
	"Nasha",
	"Natisinahikaniwoc",
	"Ngokweenkcukacha",
	"Niibiwa-mazina'igan",
	"Nká",
	"Nünamakanäd",
	"Obrázok",
	"Ofbeeldienge",
	"Ofbeelding",
	"Ofbyld",
	"Ortam",
	"Papeles",
	"Patas bntasan",
	"Payiil",
	"Payl",
	"Paypay",
	"Payìil",
	"Pego",
	"Phương tiện",
	"Picha",
	"Pilt",
	"Plaetje",
	"Plik",
	"Pāki",
	"Pāpaho",
	"Ragiv",
	"Rakitra",
	"Resim",
	"Restr",
	"Restren",
	"Rikcha",
	"Räsem",
	"Saadhan",
	"Sarana",
	"Sary",
	"Seswantšho",
	"Setshwantsho",
	"Sineqetj a vecik",
	"Sitelen",
	"Skeda",
	"Skeudenn",
	"Slika",
	"Soubor",
	"Stampa",
	"Su'wret",
	"Swret",
	"Súbor",
	"Ta'ãnga",
	"Taanalis",
	"Takwikwil",
	"Talaksan",
	"Tangan",
	"Taspa",
	"Tasvir",
	"Tiedosto",
	"Tinkundla",
	"Tipatcimoctakewin",
	"Tiätuvuárkká",
	"Tugna",
	"Tóng-àn",
	"Tập tin",
	"Ugasan",
	"Usòrò",
	"Vaizdas",
	"Velsku",
	"Waihona",
	"Wasilah",
	"Wepo",
	"Wobraz",
	"Wékpo",
	"Wêne",
	"Wópȟaȟta",
	"Xibaarukaay",
	"Ymele",
	"Yɛwliɖonuji",
	"Zūrbrukis",
	"Àwòrán",
	"Ákwúkwó orünotu",
	"Áméwn igò",
	"Émâge",
	"Íomhá",
	"Òbrôzk",
	"Ùng-giông",
	"Īxiptli",
	"Şəkil",
	"Ɓeɓola",
	"Αρχείο",
	"Αρχείον",
	"Εικόνα",
	"Εικόναν",
	"Μέσο",
	"Μέσον",
	"Акс",
	"Амедиа",
	"Артовкс",
	"Афаил",
	"Аһар",
	"Билэ",
	"Боомг",
	"Ви́дъ",
	"Видъ",
	"Выява",
	"Датотека",
	"Дѣло",
	"Зображення",
	"Зураг",
	"Зург",
	"Изображение",
	"Картинка",
	"Меди",
	"Медиа",
	"Медий",
	"Медиум",
	"Медия",
	"Медиј",
	"Медија",
	"Медйа",
	"Медіа",
	"Миэдийэ",
	"Миэдьийэ",
	"Мультымедыя",
	"Мэдыя",
	"Ныв",
	"Няйф",
	"Ойуу",
	"Податотека",
	"Ресим",
	"Рәсем",
	"Слика",
	"Срѣдьства",
	"Сурат",
	"Суред",
	"Сурет",
	"Сурт",
	"Таспа",
	"Файл",
	"Фотографија",
	"Хlум",
	"Ӳкерчĕк",
	"Մեդիա",
	"Պատկեր",
	"בילד",
	"טעקע",
	"מדיה",
	"מעדיע",
	"קובץ",
	"תמונה",
	"أسگ",
	"انځور",
	"اکس",
	"تاسپا",
	"تصویر",
	"جانیا",
	"دوتنه",
	"ذريعات",
	"رسانه",
	"رسانه\u200cای",
	"رسانگ",
	"رسنۍ",
	"زریعہ",
	"سۋرەت",
	"صورة",
	"عکس",
	"عڪس",
	"فاءيل",
	"فائل",
	"فاىل",
	"فايل",
	"فایل",
	"فيشي",
	"فَیِل",
	"مديا",
	"مدیا",
	"ملف",
	"مه\u200cدیا",
	"ميديا",
	"میدیا",
	"میڈیا",
	"ورق",
	"وسائط",
	"وسیط",
	"پرونده",
	"پەڕگە",
	"ڤارئسگأر",
	"ھۆججەت",
	"ۋاسىتە",
	"ܠܦܦܐ",
	"ܡܝܕܝܐ",
	"މީޑިއާ",
	"ފައިލު",
	"ފައިލް",
	"ߞߐߕߐ߮",
	"ߟߊߛߋߢߊߥߙߍ",
	"किपा",
	"चित्र",
	"चित्रं",
	"चित्रम्",
	"पटिमा",
	"फ़ाइल",
	"फाइल",
	"फाईल",
	"फायल",
	"माध्यम",
	"माध्यमम्",
	"मिडिया",
	"मीडिया",
	"मेडिया",
	"सञ्चिका",
	"চিত্র",
	"চিত্ৰ",
	"ছবি",
	"মাধ্যম",
	"মিডিয়া",
	"ਤਸਵੀਰ",
	"ਮੀਡੀਆ",
	"ચિત્ર",
	"દ્રશ્ય-શ્રાવ્ય (મિડિયા)",
	"ଫାଇଲ",
	"ମାଧ୍ୟମ",
	"ஊடகம்",
	"படிமம்",
	"దస్త్రం",
	"ఫైలు",
	"బొమ్మ",
	"మీడియా",
	"ಚಿತ್ರ",
	"ಫೈಲ್",
	"ಮಾದ್ಯಮೊ",
	"ಮೀಡಿಯ",
	"ചി",
	"ചിത്രം",
	"പ്ര",
	"പ്രമാണം",
	"മീഡിയ",
	"ගොනුව",
	"මාධ්\u200dයය",
	"රූපය",
	"ภาพ",
	"สื่อ",
	"ไฟล์",
	"ສື່",
	"ສື່ອ",
	"ຮູບ",
	"མི་ཌི་ཡ་།",
	"ཡིག་ཆ།",
	"ဖိုင်",
	"ဖုဲင်",
	"မီဒီယာ",
	"မဳဒဳယာ",
	"ဝှာင်",
	"သိုဝ်ႇၶၢဝ်ႇ",
	"ၾၢႆႇ",
	"მედია",
	"სურათი",
	"ფაილი",
	"ሜድያ",
	"ስዕል",
	"ፋይል",
	"មីឌា",
	"មេឌា",
	"រូបភាព",
	"ឯកសារ",
	"ᥛᥤᥱ ᥖᥤᥱ ᥕᥣᥱ",
	"ᥜᥣᥭᥱ",
	"ᨆᨙᨉᨗᨐ",
	"ᨕᨈᨑᨚ",
	"ᨼᩱᩃ᩺",
	"ᩈᩨ᩵",
	"ᱢᱤᱰᱤᱭᱟ",
	"ᱨᱮᱫ",
	"Ⲡⲕⲟⲓϩⲓ",
	"Ⲫⲙⲉⲥⲟⲧⲏⲥ",
	"ⴰⴼⴰⵢⵍⵓ",
	"ⵎⵉⴷⵢⴰ",
	"ファイル",
	"メディア",
	"图",
	"图像",
	"图片",
	"圖",
	"圖像",
	"圖片",
	"媒体",
	"媒体文件",
	"媒体档案",
	"媒體",
	"媒體文件",
	"媒體檔案",
	"文件",
	"文檔",
	"档",
	"档案",
	"檔",
	"檔案",
	"画像",
	"ꠚꠣꠁꠟ",
	"ꠝꠤꠒꠤꠀ",
	"ꦧꦂꦏꦱ꧀",
	"ꦩꦺꦝꦶꦪꦃ",
	"ꯃꯦꯗꯤꯌꯥ",
	"ꯐꯥꯏꯜ",
	"그림",
	"미디어",
	"파일",
	"𐍆𐌴𐌹𐌻𐌰",
	"𑄜𑄭𑄣𑄴",
	"𑄟𑄨𑄓𑄨𑄠",
}
