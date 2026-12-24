package editor

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// Command is something a key can do.
type Command struct {
	Name string
	Doc  string
	run  func(*Editor)
}

// commands has every command by name.
var commands = map[string]*Command{}

var commandList []Command

// The list refers to functions that refer to the commands, so it cannot be
// given where it is declared.
func init() {
	move := func(f func(t text.Rope, cursor, n int) int) func(*Editor) {
		return func(e *Editor) { e.move(f) }
	}
	word := func(m wordMotion) func(*Editor) {
		return func(e *Editor) { e.moveWords(m) }
	}
	find := func(back, till bool) func(*Editor) {
		return func(e *Editor) { e.find(back, till) }
	}
	half := func(v *View) int { return max(v.height/2, 1) }
	page := func(v *View) int { return max(v.height-2, 1) }

	commandList = []Command{
		{"move_char_left", "Move left", move(func(t text.Rope, at, n int) int {
			for range n {
				at = t.PrevGrapheme(at)
			}
			return at
		})},
		{"move_char_right", "Move right", move(func(t text.Rope, at, n int) int {
			for range n {
				at = t.NextGrapheme(at)
			}
			return at
		})},
		{"move_line_down", "Move down", func(e *Editor) { e.moveVertically(1) }},
		{"move_line_up", "Move up", func(e *Editor) { e.moveVertically(-1) }},
		{"next_word_start", "Move to start of next word", word(wordMotion{starts: true})},
		{"next_word_end", "Move to end of next word", word(wordMotion{})},
		{"prev_word_start", "Move to start of previous word", word(wordMotion{back: true})},
		{"next_long_word_start", "Move to start of next word, with punctuation", word(wordMotion{starts: true, long: true})},
		{"next_long_word_end", "Move to end of next word, with punctuation", word(wordMotion{long: true})},
		{"prev_long_word_start", "Move to start of previous word, with punctuation", word(wordMotion{back: true, long: true})},
		{"find_char", "Find next character", find(false, false)},
		{"find_till_char", "Find next character, stop short of it", find(false, true)},
		{"find_char_back", "Find previous character", find(true, false)},
		{"find_till_char_back", "Find previous character, stop short of it", find(true, true)},
		{"repeat_find", "Repeat last character find", func(e *Editor) {
			if e.findLast != nil {
				e.findLast(e)
			}
		}},
		{"goto_line_start", "Go to line start", move(func(t text.Rope, at, _ int) int { return t.LineStart(t.Line(at)) })},
		{"goto_line_end", "Go to line end", (*Editor).gotoLineEnd},
		{"goto_first_nonblank", "Go to first non-blank in line", move(func(t text.Rope, at, _ int) int {
			line := t.Line(at)
			return t.LineStart(line) + len(leadingSpace(t, t.LineStart(line), t.LineEnd(line)))
		})},
		{"goto_file_start", "Go to first line (or line [count])", func(e *Editor) { e.gotoLine(max(e.count, 1)) }},
		{"goto_line", "Go to line [count]", func(e *Editor) {
			if e.count > 0 {
				e.gotoLine(e.count)
			}
		}},
		{"goto_last_line", "Go to last line", func(e *Editor) { e.gotoLine(lastLine(e.view.doc.text) + 1) }},
		{"goto_last_change", "Go to last change (again: the one before)", (*Editor).gotoLastChange},
		{"goto_last_position", "Go to position when last closed", func(e *Editor) {
			if d := e.view.doc; d.hasLast {
				e.setSelection(e.view, edit.Select(0, e.moveTo(d.text, e.view.sel.Primary(), d.last.Primary().Head)))
			} else {
				e.fail(errors.New("it is not known where the cursor was last"))
			}
		}},
		{"goto_window_top", "Go to top of window", func(e *Editor) { e.gotoWindow(0) }},
		{"goto_window_centre", "Go to centre of window", func(e *Editor) { e.gotoWindow(e.view.height / 2) }},
		{"goto_window_bottom", "Go to bottom of window", func(e *Editor) { e.gotoWindow(e.view.height - 1) }},
		{"next_paragraph", "Go to next paragraph", func(e *Editor) { e.moveParagraph(false) }},
		{"previous_paragraph", "Go to previous paragraph", func(e *Editor) { e.moveParagraph(true) }},
		{"half_page_down", "Half page down", func(e *Editor) { e.page(e.view, half(e.view)*e.times()) }},
		{"half_page_up", "Half page up", func(e *Editor) { e.page(e.view, -half(e.view)*e.times()) }},
		{"page_down", "Page down", func(e *Editor) { e.page(e.view, page(e.view)*e.times()) }},
		{"page_up", "Page up", func(e *Editor) { e.page(e.view, -page(e.view)*e.times()) }},
		{"scroll_down", "Scroll down", func(e *Editor) { e.scroll(e.view, e.times()) }},
		{"scroll_up", "Scroll up", func(e *Editor) { e.scroll(e.view, -e.times()) }},
		{"align_view_centre", "Scroll cursor to centre", func(e *Editor) { e.align(e.view.height / 2) }},
		{"align_view_top", "Scroll cursor to top", func(e *Editor) { e.align(0) }},
		{"align_view_bottom", "Scroll cursor to bottom", func(e *Editor) { e.align(e.view.height - 1) }},

		{"next_buffer", "Next buffer", func(e *Editor) { e.cycle(e.times()) }},
		{"previous_buffer", "Previous buffer", func(e *Editor) { e.cycle(-e.times()) }},
		{"last_accessed_buffer", "Last used buffer", func(e *Editor) {
			if !slices.Contains(e.docs, e.last) {
				e.fail(errors.New("there is no other buffer"))
				return
			}
			e.show(e.last)
		}},

		{"vsplit", "Split side by side", func(e *Editor) { e.fail(e.splitView(true)) }},
		{"hsplit", "Split top and bottom", func(e *Editor) { e.fail(e.splitView(false)) }},
		{"close_view", "Close split", func(e *Editor) { e.fail(e.closeView()) }},
		{"close_other_views", "Close other splits", (*Editor).closeOthers},
		{"next_view", "Go to next split", (*Editor).focusNext},
		{"view_left", "Go to split on the left", func(e *Editor) { e.focusTowards(-1, 0) }},
		{"view_right", "Go to split on the right", func(e *Editor) { e.focusTowards(1, 0) }},
		{"view_up", "Go to split above", func(e *Editor) { e.focusTowards(0, -1) }},
		{"view_down", "Go to split below", func(e *Editor) { e.focusTowards(0, 1) }},

		{"select_mode", "Toggle select mode", func(e *Editor) {
			if e.mode == Select {
				e.mode = Normal
			} else {
				e.mode = Select
			}
		}},
		{"normal_mode", "Normal mode", func(e *Editor) {
			if e.mode == Insert {
				e.endWord()
				e.endFill()
			} else {
				e.markMatches("")
			}
			e.mode = Normal
		}},
		{"extend_line_below", "Select line (repeatable)", (*Editor).extendLine},
		{"extend_to_line_bounds", "Extend selection to whole lines", func(e *Editor) {
			e.transform(func(t text.Rope, r edit.Range) edit.Range { return directed(linesOf(t, r), r) })
			e.view.byLine = true
		}},
		{"select_all", "Select whole file", func(e *Editor) {
			e.setSelection(e.view, edit.Select(0, edit.Range{Head: e.view.doc.text.Len()}))
		}},
		{"select_regex", "Select regex matches in selection", func(e *Editor) { e.promptSelect(selectMatches) }},
		{"split_selection", "Split selection at regex matches", func(e *Editor) { e.promptSelect(splitAtMatches) }},
		{"keep_selections", "Keep selections that match regex", func(e *Editor) { e.promptSelect(keepMatching) }},
		{"remove_selections", "Remove selections that match regex", func(e *Editor) { e.promptSelect(removeMatching) }},
		{"split_selection_on_newline", "Split selection into lines", (*Editor).splitLines},
		{"copy_selection_on_next_line", "Add cursor on next line", func(e *Editor) { e.copySelection(1) }},
		{"copy_selection_on_prev_line", "Add cursor on previous line", func(e *Editor) { e.copySelection(-1) }},
		{"keep_primary_selection", "Keep only primary selection", func(e *Editor) { e.setSelection(e.view, e.view.sel.OnlyPrimary()) }},
		{"remove_primary_selection", "Remove primary selection", func(e *Editor) {
			e.setSelection(e.view, e.view.sel.Remove(e.view.sel.PrimaryIndex()))
		}},
		{"collapse_selection", "Collapse selection to cursor", func(e *Editor) {
			e.transform(func(t text.Rope, r edit.Range) edit.Range { return edit.Point(r.Cursor(t)) })
		}},
		{"flip_selections", "Swap cursor and other end of selection", func(e *Editor) {
			e.transform(func(_ text.Rope, r edit.Range) edit.Range { return r.Flip() })
		}},
		{"ensure_selections_forward", "Move cursor to end of selection", func(e *Editor) {
			e.transform(func(_ text.Rope, r edit.Range) edit.Range { return edit.Range{Anchor: r.From(), Head: r.To()} })
		}},
		{"rotate_selections_forward", "Make next selection primary", func(e *Editor) { e.setSelection(e.view, e.view.sel.Rotate(e.times())) }},
		{"rotate_contents_forward", "Rotate text between selections forwards", func(e *Editor) { e.rotateContents(e.times()) }},
		{"rotate_contents_backward", "Rotate text between selections backwards", func(e *Editor) { e.rotateContents(-e.times()) }},
		{"rotate_selections_backward", "Make previous selection primary", func(e *Editor) { e.setSelection(e.view, e.view.sel.Rotate(-e.times())) }},
		{"trim_selections", "Trim spaces from ends of selection", (*Editor).trim},
		{"align_selections", "Align selections in columns", func(e *Editor) {
			if err := e.alignSelections(); err != nil {
				e.fail(err)
			}
		}},

		{"expand_selection", "Expand selection to enclosing syntax", (*Editor).expand},
		{"shrink_selection", "Shrink selection to inner syntax", (*Editor).shrink},
		{"select_next_sibling", "Select next syntax node", func(e *Editor) { e.sibling(false) }},
		{"select_prev_sibling", "Select previous syntax node", func(e *Editor) { e.sibling(true) }},
		{"match_brackets", "Go to matching bracket", (*Editor).matchBracket},
		{"select_textobject_around", "Select around object", func(e *Editor) { e.selectObject(true) }},
		{"select_textobject_inside", "Select inside object", func(e *Editor) { e.selectObject(false) }},
		{"surround_add", "Surround selection with pair", (*Editor).surroundAdd},
		{"surround_replace", "Replace surrounding pair", (*Editor).surroundReplace},
		{"surround_delete", "Delete surrounding pair", (*Editor).surroundDelete},

		{"insert_mode", "Insert before selection", func(e *Editor) {
			e.enterInsert(func(_ text.Rope, r edit.Range) edit.Range { return edit.Range{Anchor: r.To(), Head: r.From()} })
		}},
		{"append_mode", "Insert after selection", func(e *Editor) {
			e.enterInsert(func(_ text.Rope, r edit.Range) edit.Range { return edit.Range{Anchor: r.From(), Head: r.To()} })
		}},
		{"insert_at_line_start", "Insert at line start", func(e *Editor) {
			e.enterInsert(func(t text.Rope, r edit.Range) edit.Range {
				line := t.Line(r.Cursor(t))
				if h := e.view.doc.hex; h != nil {
					return edit.Point(t.LineStart(line) + h.offsetWidth(t, line))
				}
				return edit.Point(t.LineStart(line) + len(leadingSpace(t, t.LineStart(line), t.LineEnd(line))))
			})
		}},
		{"insert_at_line_end", "Insert at line end", func(e *Editor) {
			e.enterInsert(func(t text.Rope, r edit.Range) edit.Range { return edit.Point(t.LineEnd(t.Line(r.Cursor(t)))) })
		}},
		{"open_below", "Insert on new line below", func(e *Editor) { e.openLine(false) }},
		{"open_above", "Insert on new line above", func(e *Editor) { e.openLine(true) }},
		{"delete_selection", "Delete selection", func(e *Editor) { e.yank(e.registers.take()); e.deleteSelection() }},
		{"delete_selection_noyank", "Delete selection without yanking", func(e *Editor) { e.deleteSelection() }},
		{"change_selection", "Change selection (delete and insert)", func(e *Editor) { e.yank(e.registers.take()); e.changeSelection() }},
		{"change_selection_noyank", "Change selection without yanking", func(e *Editor) { e.changeSelection() }},
		{"yank", "Yank selection", func(e *Editor) { e.yankAndSay(e.registers.take()) }},
		{"yank_to_clipboard", "Yank selection to clipboard", func(e *Editor) { e.yankAndSay(clipboardRegister) }},
		{"paste_after", "Paste after selection", func(e *Editor) { e.pasteRegister(e.registers.take(), pasteAfter) }},
		{"paste_before", "Paste before selection", func(e *Editor) { e.pasteRegister(e.registers.take(), pasteBefore) }},
		{"replace_with_yanked", "Replace selection with yanked text", func(e *Editor) { e.pasteRegister(e.registers.take(), pasteOver) }},
		{"paste_clipboard_after", "Paste clipboard after selection", func(e *Editor) { e.pasteRegister(clipboardRegister, pasteAfter) }},
		{"paste_clipboard_before", "Paste clipboard before selection", func(e *Editor) { e.pasteRegister(clipboardRegister, pasteBefore) }},
		{"replace_with_clipboard", "Replace selection with clipboard", func(e *Editor) { e.pasteRegister(clipboardRegister, pasteOver) }},
		{"select_register", "Choose register for next command", func(e *Editor) {
			e.onChar, e.charHints = func(c rune) { e.registers.chosen = c }, e.registerHints(true)
		}},
		{"register_picker", "Show registers", (*Editor).pickRegister},
		{"replace", "Replace each character in selection", func(e *Editor) {
			e.onChar = func(c rune) {
				s := string(c)
				if c == '\n' {
					s = e.view.doc.eol
				}
				if e.view.doc.hex != nil {
					e.mapBytes(func(string) string { return s }, true)
					return
				}
				e.mapGraphemes(func(string) string { return s })
			}
		}},
		{"switch_case", "Switch case", func(e *Editor) { e.mapGraphemes(switchCase) }},
		{"switch_to_lowercase", "Make lower case", func(e *Editor) { e.mapGraphemes(strings.ToLower) }},
		{"switch_to_uppercase", "Make upper case", func(e *Editor) { e.mapGraphemes(strings.ToUpper) }},
		{"change_naming", "Change naming style (snake_case, camelCase ...)", (*Editor).askNaming},
		{"reflow", "Fit text or comment to width (count: columns)", func(e *Editor) { e.fail(e.reflow(e.count)) }},
		{"format_selections", "Format selected lines", (*Editor).formatSelections},
		{"indent", "Indent lines", (*Editor).indentLines},
		{"unindent", "Unindent lines", (*Editor).unindentLines},
		{"increment", "Increase number", func(e *Editor) { e.increment(e.times()) }},
		{"decrement", "Decrease number", func(e *Editor) { e.increment(-e.times()) }},
		{"accept_inlay_hints", "Insert the selected inlay hints as text", (*Editor).acceptInlayHints},
		{"toggle_comments", "Toggle comments", (*Editor).toggleComments},
		{"move_lines_down", "Move selected lines down", func(e *Editor) { e.moveSelectedLines(true) }},
		{"move_lines_up", "Move selected lines up", func(e *Editor) { e.moveSelectedLines(false) }},
		{"swap_next", "Swap argument, port or entry with next", func(e *Editor) { e.swapItems(false) }},
		{"swap_previous", "Swap argument, port or entry with previous", func(e *Editor) { e.swapItems(true) }},
		{"join_selections", "Join lines", (*Editor).joinLines},
		{"add_blank_line_below", "Add empty line below", func(e *Editor) { e.addBlankLines(false) }},
		{"add_blank_line_above", "Add empty line above", func(e *Editor) { e.addBlankLines(true) }},
		{"repeat_change", "Repeat last change", (*Editor).repeatChange},
		{"record_macro", "Start or stop recording macro", (*Editor).recordMacro},
		{"replay_macro", "Play macro", (*Editor).replayMacro},
		{"undo", "Undo", func(e *Editor) { e.travel("there is nothing to undo", (*edit.History).Undo) }},
		{"redo", "Redo", func(e *Editor) { e.travel("there is nothing to redo", (*edit.History).Redo) }},
		{"earlier", "Go to earlier state (across undo branches)", func(e *Editor) {
			n := e.times()
			e.count = 0
			e.travel("this is the earliest state", func(h *edit.History) (edit.Transaction, bool) { return h.Earlier(n) })
		}},
		{"later", "Go to later state (across undo branches)", func(e *Editor) {
			n := e.times()
			e.count = 0
			e.travel("this is the latest state", func(h *edit.History) (edit.Transaction, bool) { return h.Later(n) })
		}},

		{"search", "Search (regex)", func(e *Editor) { e.promptSearch(false) }},
		{"search_back", "Search backwards (regex)", func(e *Editor) { e.promptSearch(true) }},
		{"search_next", "Go to next match", func(e *Editor) { e.searchAgain(false) }},
		{"search_prev", "Go to previous match", func(e *Editor) { e.searchAgain(true) }},
		{"search_selection", "Search for selected text", (*Editor).searchSelection},
		{"file_picker", "Find file in the project", func(e *Editor) { e.pickFileFrom(true) }},
		{"file_picker_in_current_directory", "Find file in the working directory", func(e *Editor) { e.pickFileFrom(false) }},
		{"buffer_picker", "Switch buffer", (*Editor).pickBuffer},
		{"undo_picker", "Show undo tree", (*Editor).pickUndo},
		{"recent_files", "Open recent file", (*Editor).pickRecent},
		{"global_search", "Search project (regex)", (*Editor).grep},
		{"shell_pipe", "Pipe selections through shell command", (*Editor).promptPipe},
		{"shell_command", "Run shell command in the terminal", func(e *Editor) { e.promptTyped("!") }},
		{"todo_picker", "List what is left to do in project", (*Editor).pickTodo},
		{"last_picker", "Reopen last list", (*Editor).reopenPicker},
		{"session_picker", "List sessions, to open, add or remove one", (*Editor).pickSession},
		{"quicklist", "Show or hide quicklist", (*Editor).toggleQuicklist},
		{"explorer", "Go to explorer, or hide it", (*Editor).toggleExplorer},
		{"explorer_open", "Open file or directory (explorer)", onRow(openRow(openHere))},
		{"explorer_open_below", "Open file in split below (explorer)", onRow(openRow(openBelow))},
		{"explorer_open_beside", "Open file in split beside (explorer)", onRow(openRow(openBeside))},
		{"explorer_expand", "Open directory (explorer)", onRow(expandRow)},
		{"explorer_collapse", "Close directory, or go to parent (explorer)", onRow(collapseRow)},
		{"explorer_show_all", "Show or hide what is left out (explorer)", (*Editor).toggleLeftOut},
		{"explorer_create", "Create file or directory (explorer)", onRow(createHere)},
		{"explorer_rename", "Rename or move (explorer)", onRow(renameHere)},
		{"explorer_delete", "Delete selected (explorer)", (*Editor).deleteRows},
		{"explorer_stage", "Stage selected (explorer)", func(e *Editor) { e.stageRows(false) }},
		{"explorer_unstage", "Unstage selected (explorer)", func(e *Editor) { e.stageRows(true) }},
		{"goto_next_quicklist_entry", "Go to next in quicklist", func(e *Editor) { e.stepQuick(e.times()) }},
		{"goto_prev_quicklist_entry", "Go to previous in quicklist", func(e *Editor) { e.stepQuick(-e.times()) }},
		{"goto_first_quicklist_entry", "Go to first in quicklist", func(e *Editor) { e.jump(func() { e.endQuick(false) }) }},
		{"goto_last_quicklist_entry", "Go to last in quicklist", func(e *Editor) { e.jump(func() { e.endQuick(true) }) }},
		{"jump_backward", "Jump back", func(e *Editor) { e.goBack(e.times()) }},
		{"jump_forward", "Jump forward", func(e *Editor) { e.goBack(-e.times()) }},
		{"save_jump", "Save position to jumps", (*Editor).saveJump},
		{"jump_picker", "Show jumps", (*Editor).pickJump},
		{"goto_word", "Jump to word by label", (*Editor).gotoWord},
		{"goto_other_column", "Go to same byte in other column (hex)", (*Editor).otherColumn},
		{"goto_definition", "Go to definition", func(e *Editor) { e.gotoAnswer("definition", "definition", "Definitions", nil) }},
		{"goto_declaration", "Go to declaration", func(e *Editor) { e.gotoAnswer("declaration", "declaration", "Declarations", nil) }},
		{"goto_type_definition", "Go to type definition", func(e *Editor) { e.gotoAnswer("typeDefinition", "type definition", "Type definitions", nil) }},
		{"goto_implementation", "Go to implementation", func(e *Editor) { e.gotoAnswer("implementation", "implementation", "Implementations", nil) }},
		{"goto_references", "List references", func(e *Editor) {
			e.gotoAnswer("references", "reference", "References", map[string]any{"context": map[string]any{"includeDeclaration": true}})
		}},
		{"hover", "Show documentation", (*Editor).showHover},
		{"goto_next_diagnostic", "Go to next error or warning", func(e *Editor) { e.gotoDiagnostic(false) }},
		{"goto_prev_diagnostic", "Go to previous error or warning", func(e *Editor) { e.gotoDiagnostic(true) }},
		{"goto_last_diagnostic", "Go to last error or warning", func(e *Editor) { e.gotoEndDiagnostic(true) }},
		{"goto_first_diagnostic", "Go to first error or warning", func(e *Editor) { e.gotoEndDiagnostic(false) }},
		{"diagnostics_picker", "List errors and warnings in this file", (*Editor).pickDiagnostic},
		{"workspace_diagnostics_picker", "List errors and warnings in the workspace", (*Editor).pickWorkspaceDiagnostic},
		{"symbol_picker", "Find symbol in this file", (*Editor).pickSymbol},
		{"workspace_symbol_picker", "Find symbol in the workspace", (*Editor).pickWorkspaceSymbol},
		{"set_mark", "Set mark", func(e *Editor) { e.onChar = e.setMark }},
		{"goto_mark", "Go to mark", func(e *Editor) { e.onChar, e.charHints = e.goToMark, e.markHints() }},
		{"remove_mark", "Remove mark from line", (*Editor).removeMarkHere},
		{"mark_picker", "Show marks", (*Editor).pickMark},
		{"command_palette", "Show all commands", (*Editor).pickCommand},
		{"command_mode", "Enter command", (*Editor).promptCommand},
		{"suspend", "Suspend heka", func(e *Editor) { e.suspend = true }},

		{"insert_newline", "Insert new line", (*Editor).insertNewline},
		{"insert_tab", "Indent, or go to next snippet field", func(e *Editor) {
			if !e.nextStop(1) {
				e.insertText(e.view.doc.indent)
			}
		}},
		{"prev_snippet_stop", "Go to previous snippet field", func(e *Editor) { e.nextStop(-1) }},
		{"select_uses", "Select all uses of symbol in this file", (*Editor).selectUses},
		{"write_colour", "Change colour format", (*Editor).writeColour},
		{"goto_file", "Open file or URL at cursor", (*Editor).gotoFile},
		{"goto_hint", "Go to source of inlay hint", (*Editor).gotoHint},
		{"callers", "Show callers", func(e *Editor) { e.pickHierarchy(callers) }},
		{"calls", "Show calls made by function", func(e *Editor) { e.pickHierarchy(callees) }},
		{"supertypes", "Show supertypes", func(e *Editor) { e.pickHierarchy(supers) }},
		{"subtypes", "Show subtypes", func(e *Editor) { e.pickHierarchy(subs) }},
		{"goto_next_hunk", "Go to next hunk", func(e *Editor) { e.gotoHunk(false) }},
		{"goto_prev_hunk", "Go to previous hunk", func(e *Editor) { e.gotoHunk(true) }},
		{"stage_hunk", "Stage hunk", func(e *Editor) { e.fail(e.stageHunks(false)) }},
		{"unstage_hunk", "Unstage hunk", func(e *Editor) { e.fail(e.stageHunks(true)) }},
		{"changes_picker", "Show all changes", (*Editor).pickChange},
		{"commit", "Commit staged changes", (*Editor).startCommit},
		{"blame_line", "Line blame (repeatable)", func(e *Editor) { e.fail(e.blame()) }},
		{"file_history", "Show file history", func(e *Editor) { e.fail(e.pickHistory()) }},
		{"diff_view", "Toggle side-by-side diff", func(e *Editor) { e.fail(e.compareCommitted()) }},
		{"reset_hunk", "Discard unstaged changes in hunk", func(e *Editor) { e.fail(e.resetHunks()) }},
		{"goto_next_conflict", "Go to next conflict", func(e *Editor) { e.gotoConflict(false) }},
		{"goto_prev_conflict", "Go to previous conflict", func(e *Editor) { e.gotoConflict(true) }},
		{"take_ours", "Take ours", func(e *Editor) { e.fail(e.solve(sides{ours: true})) }},
		{"take_theirs", "Take theirs", func(e *Editor) { e.fail(e.solve(sides{theirs: true})) }},
		{"take_both", "Take both", func(e *Editor) { e.fail(e.solve(sides{true, true})) }},
		{"take_neither", "Take neither", func(e *Editor) { e.fail(e.solve(sides{})) }},
		{"merge_view", "Toggle merge view", func(e *Editor) { e.fail(e.toggleMerge()) }},
		{"diff_put", "Put change into other side", func(e *Editor) { e.fail(e.carry(false)) }},
		{"diff_get", "Take change from other side", func(e *Editor) { e.fail(e.carry(true)) }},
		{"toggle_fold", "Toggle fold", (*Editor).toggleFold},
		{"open_fold", "Open fold", func(e *Editor) { e.openFold(false) }},
		{"close_fold", "Close fold", func(e *Editor) { e.closeFold(false) }},
		{"open_folds_inside", "Open fold and all inside", func(e *Editor) { e.openFold(true) }},
		{"close_folds_inside", "Close fold and all inside", func(e *Editor) { e.closeFold(true) }},
		{"open_all_folds", "Open all folds", (*Editor).openAllFolds},
		{"close_all_folds", "Close all folds", (*Editor).closeAllFolds},
		{"goto_next_fold", "Go to next fold", func(e *Editor) { e.gotoFold(false) }},
		{"goto_prev_fold", "Go to previous fold", func(e *Editor) { e.gotoFold(true) }},
		{"mark_fold", "Add fold markers around selected lines", (*Editor).markFold},
		{"goto_related", "Go to code related to error", (*Editor).gotoRelated},
		{"rename_symbol", "Rename symbol everywhere", (*Editor).renameSymbol},
		{"code_action", "Show fixes and other code actions", (*Editor).pickAction},
		{"completion", "Show completions", func(e *Editor) { e.complete("", true) }},
		{"insert_register", "Insert register", func(e *Editor) {
			e.charHints = e.registerHints(false)
			e.onChar = func(c rune) {
				values, err := e.registers.read(c)
				if len(values) > 0 {
					e.insertEach(values)
				}
				e.fail(err)
			}
		}},
		{"commit_undo_checkpoint", "Start new undo step", func(e *Editor) { e.view.doc.history.Checkpoint() }},
		{"delete_char_backward", "Delete previous character", func(e *Editor) { e.deleteBackward() }},
		{"delete_char_forward", "Delete next character", func(e *Editor) {
			e.deleteTo(func(t text.Rope, at int) int { return t.NextGrapheme(at) })
		}},
		{"delete_word_backward", "Delete previous word", func(e *Editor) {
			e.deleteTo(func(t text.Rope, at int) int {
				start := t.LineStart(t.Line(at))
				if at == start {
					return t.PrevGrapheme(at)
				}
				return start + wordStart(t.Text(start, at), at-start)
			})
		}},
		{"delete_word_forward", "Delete next word", func(e *Editor) {
			e.deleteTo(func(t text.Rope, at int) int { return moveWord(t, edit.Point(at), wordMotion{}, 1).Head })
		}},
		{"kill_to_line_start", "Delete to line start", func(e *Editor) {
			e.deleteTo(func(t text.Rope, at int) int {
				if start := t.LineStart(t.Line(at)); start < at {
					return start
				}
				return t.PrevGrapheme(at)
			})
		}},
		{"kill_to_line_end", "Delete to line end", func(e *Editor) {
			e.deleteTo(func(t text.Rope, at int) int {
				if end := t.LineEnd(t.Line(at)); end > at {
					return end
				}
				return t.NextGrapheme(at)
			})
		}},
	}
	for _, k := range objectKinds {
		objectOf["goto_next_"+k.name], objectOf["goto_prev_"+k.name] = k.name, k.name
		commandList = append(commandList,
			Command{"goto_next_" + k.name, "Go to next " + strings.ToLower(k.label), func(e *Editor) { e.gotoObject(k.name, false) }},
			Command{"goto_prev_" + k.name, "Go to previous " + strings.ToLower(k.label), func(e *Editor) { e.gotoObject(k.name, true) }})
	}
	for i := range commandList {
		commands[commandList[i].Name] = &commandList[i]
	}
}

// transform replaces each range.
func (e *Editor) transform(f func(text.Rope, edit.Range) edit.Range) {
	t := e.view.doc.text
	e.setSelection(e.view, e.view.sel.Transform(func(r edit.Range) edit.Range { return f(t, r) }))
}

// move moves each cursor to where f says.
func (e *Editor) move(f func(t text.Rope, cursor, n int) int) {
	n := e.times()
	e.transform(func(t text.Rope, r edit.Range) edit.Range { return e.moveTo(t, r, f(t, e.headOf(t, r), n)) })
}

func (e *Editor) moveWords(m wordMotion) {
	n := e.times()
	e.transform(func(t text.Rope, r edit.Range) edit.Range {
		out := moveWord(t, r, m, n)
		if e.mode == Select {
			return r.MoveCursor(t, out.Cursor(t), true)
		}
		return out
	})
}

func (e *Editor) find(back, till bool) {
	n := e.times()
	e.onChar = func(c rune) {
		e.findLast = func(e *Editor) {
			found, chars := false, charsIn(e.view.doc.text, c)
			e.transform(func(t text.Rope, r edit.Range) edit.Range {
				cur := r.Cursor(t)
				to, ok := findChar(t, chars, cur, back, till, n)
				if !ok {
					return r
				}
				found = true
				if e.mode != Select {
					r = edit.Point(cur)
				}
				return r.MoveCursor(t, to, true)
			})
			if !found {
				e.miss("%q was not found", c)
			}
		}
		e.findLast(e)
	}
}

// gotoLineEnd goes to the last character, where what is added next belongs
// in insert mode.
func (e *Editor) gotoLineEnd() {
	e.move(func(t text.Rope, at, _ int) int {
		line := t.Line(at)
		end := t.LineEnd(line)
		if e.mode != Insert && end > t.LineStart(line) {
			return t.PrevGrapheme(end)
		}
		return end
	})
}

// lastLine returns the last line with something on it to go to: the empty one
// after the final line end is not that.
func lastLine(t text.Rope) int {
	n := t.Lines() - 1
	if n > 0 && t.LineStart(n) == t.Len() {
		n--
	}
	return n
}

// gotoLine goes to a line, counting from 1, with only the primary cursor.
func (e *Editor) gotoLine(n int) {
	v := e.view
	t := v.doc.text
	line := max(min(n-1, lastLine(t)), 0)
	e.setSelection(v, edit.Select(0, e.moveTo(t, v.sel.Primary(), t.LineStart(line))))
}

func (e *Editor) gotoWindow(row int) {
	v := e.view
	off, _ := v.margins()
	if v.top > 0 || row > off {
		row = max(row, off)
	}
	row = min(row, v.height-1-off)
	e.gotoLine(v.LineAt(row) + 1)
}

// align scrolls so that the cursor is on a row of the window. settle then
// keeps it from being too near the edge.
func (e *Editor) align(row int) {
	v := e.view
	e.openAtCursors(v) // it can have just got there
	if v.wrapped() {
		v.showPlace(v.placeOf(e.cursor(v)), row)
		return
	}
	v.scrollTo(v.rowIn(v.doc.text.Line(e.cursor(v))) - row)
}

// moveParagraph goes to the start of the nth paragraph from here. If there are not that many it is
// the end of the text, or the start.
func (e *Editor) moveParagraph(back bool) {
	n, paragraphs := e.times(), paragraphsIn(e.view.doc.text)
	e.transform(func(t text.Rope, r edit.Range) edit.Range {
		cur := r.Cursor(t)
		line, to := t.Line(cur), 0
		if back {
			if t.LineStart(line) < cur {
				line++ // the start of this paragraph comes first
			}
			if first, ok := paragraphs.before(line, n); ok {
				to = t.LineStart(first)
			}
		} else if first, ok := paragraphs.after(line+1, n); ok {
			to = t.LineStart(first)
		} else {
			to = t.Len()
		}
		if e.mode == Select {
			out := r.MoveCursor(t, to, true) // what is at the anchor stays selected
			if to > out.Anchor {
				out.Head = to // which is not in it
			}
			return out
		}
		return edit.Range{Anchor: cur, Head: to}
	})
}

// cycle goes to the nth document after this one.
func (e *Editor) cycle(n int) {
	l := len(e.docs)
	i := slices.Index(e.docs, e.view.doc)
	e.show(e.docs[((i+n)%l+l)%l])
}

// directed returns r pointing the way that like does.
func directed(r, like edit.Range) edit.Range {
	if r.Backward() != like.Backward() {
		return r.Flip()
	}
	return r
}

// linesOf returns the whole of the lines that r is on.
func linesOf(t text.Rope, r edit.Range) edit.Range {
	first, last := lines(t, r)
	return wholeLines(t, first, last)
}

func (e *Editor) extendLine() {
	n, v := e.times(), e.view
	e.transform(func(t text.Rope, r edit.Range) edit.Range {
		first, last := lines(t, r)
		first, last = v.head(first), v.foldEnd(last) // a closed fold is one line
		add := n - 1
		if whole := wholeLines(t, first, last); whole.From() == r.From() && whole.To() == r.To() {
			add = n
		}
		return wholeLines(t, first, v.foldEnd(v.step(last, add)))
	})
	v.byLine = true
}

func (e *Editor) splitLines() {
	t := e.view.doc.text
	e.splitEach(func(r edit.Range) []edit.Range {
		var out []edit.Range
		first, last := lines(t, r)
		for line := first; line <= last; line++ {
			a, b := max(r.From(), t.LineStart(line)), min(r.To(), t.LineEnd(line))
			if a < b || first == last {
				out = append(out, edit.Range{Anchor: a, Head: max(a, b)})
			}
		}
		return out
	})
}

// splitEach replaces each range by several. If nothing is left it changes
// nothing, and says so.
func (e *Editor) splitEach(f func(edit.Range) []edit.Range) bool {
	v := e.view
	var out []edit.Range
	primary := 0
	for i, r := range v.sel.Ranges() {
		if i == v.sel.PrimaryIndex() {
			primary = len(out)
		}
		out = append(out, f(r)...)
	}
	if len(out) == 0 {
		return false
	}
	e.setSelection(v, edit.Select(min(primary, len(out)-1), out...))
	return true
}

// copySelection adds a copy of each range on the nearest line above or below
// that is long enough for it.
func (e *Editor) copySelection(step int) {
	v := e.view
	d, t := v.doc, v.doc.text
	// copied returns the copy of a range, if there is room for one.
	copied := func(r edit.Range) (edit.Range, bool) {
		first, last := lines(t, r)
		if first != last {
			return r, false // a selection of several lines has no copy to make
		}
		from := d.Column(r.From())
		to := from
		if !r.Empty() {
			to = d.Column(t.PrevGrapheme(r.To()))
		}
		for line := first + step; line >= 0 && line <= lastLine(t); line += step {
			a, b := d.atColumn(line, from), d.atColumn(line, to)
			if d.Column(a) != from && t.LineEnd(line) == a {
				continue
			}
			if t.LineEnd(line) == b && d.Column(b) != to {
				continue
			}
			return directed(edit.Range{Anchor: a, Head: t.NextGrapheme(b)}, r), true
		}
		return r, false
	}
	was, n := v.sel, e.times()
	// Only the last copies have others to make, as those of the ones before are there. at
	// is where the primary is in them, or -1 if it has got as far as it can.
	all, primary := slices.Clone(was.Ranges()), was.PrimaryIndex()
	last, at := was.Ranges(), primary
	for range n {
		var next []edit.Range
		to := -1
		for i, r := range last {
			if c, ok := copied(r); ok {
				if i == at {
					to, primary = len(next), len(all)+len(next)
				}
				next = append(next, c)
			}
		}
		if len(next) == 0 {
			break
		}
		all = append(all, next...)
		last, at = next, to
	}
	sel := edit.Select(primary, all...)
	distinct := map[edit.Range]bool{}
	for _, r := range all {
		distinct[r] = true
	}
	if len(distinct) > len(sel.Ranges()) {
		// Some have become one, of which a copy can be another than theirs.
		for sel = was; n > 0; n-- {
			all, primary = slices.Clone(sel.Ranges()), sel.PrimaryIndex()
			for i, r := range sel.Ranges() {
				if c, ok := copied(r); ok {
					if i == sel.PrimaryIndex() {
						primary = len(all)
					}
					all = append(all, c)
				}
			}
			next := edit.Select(primary, all...)
			if next.Equal(sel) {
				break
			}
			sel = next
		}
	}
	e.setSelection(v, sel)
}

// maxAdded is how many bytes one key can add, so that a count that was typed by mistake does
// not take all the memory there is.
const maxAdded = 64 << 20

var errTooMuch = fmt.Errorf("that would add more than %d MB", maxAdded>>20)

// tooMuch reports whether so many times a number of bytes are more than that, and says so.
func (e *Editor) tooMuch(times, bytes int) bool {
	if bytes == 0 || times <= maxAdded/bytes {
		return false
	}
	err := errTooMuch
	if times > 1 {
		err = fmt.Errorf("%d times is too much: %w", times, err)
	}
	e.fail(err)
	return true
}

// fits reports whether one of some values can go in at each selection so many times, and says so
// if not. The last of them goes in again if there are more selections. If each goes in once at
// most it always fits, however long they are: that much was there before.
func (e *Editor) fits(values []string, times int) bool {
	n, size := e.view.sel.Len(), 0
	for _, s := range values[:min(n, len(values))] {
		size += len(s)
	}
	again := max(n-len(values), 0)
	size += again * len(values[len(values)-1])
	return again == 0 && times == 1 || !e.tooMuch(times, size)
}

func (e *Editor) trim() {
	t := e.view.doc.text
	if !e.splitEach(func(r edit.Range) []edit.Range {
		s := t.Text(r.From(), r.To())
		left := len(s) - len(strings.TrimLeftFunc(s, unicode.IsSpace))
		s = strings.TrimSpace(s)
		if s == "" {
			return nil
		}
		from := r.From() + left
		return []edit.Range{directed(edit.Range{Anchor: from, Head: from + len(s)}, r)}
	}) {
		e.setSelection(e.view, e.view.sel.OnlyPrimary())
	}
}

// enterInsert goes to insert mode with each range as f makes it. The head is
// where text goes in.
func (e *Editor) enterInsert(f func(text.Rope, edit.Range) edit.Range) {
	e.transform(f)
	e.mode = Insert
}

func (e *Editor) openLine(above bool) {
	if e.view.doc.hex != nil {
		e.addToRow(above)
		return
	}
	v, d := e.view, e.view.doc
	t, eol := d.text, d.eol
	e.change(func(_ int, r edit.Range) (edit.Change, func(int) edit.Range) {
		first, last := lines(t, r)
		first, last = v.head(first), v.foldEnd(last)
		ws := d.indentBelow(last)
		if !e.options.ContinueComments {
			// Then it is a line as any other.
		} else if c, ok := d.commentOn(last, t.LineEnd(last)); ok {
			ws = c.lead
		} else if after, ok := d.afterStars(last, t.LineEnd(last)); ok {
			ws = after
		}
		at, s, cursor := t.LineEnd(last), eol+ws, len(eol)+len(ws)
		if above {
			ws = d.indentAbove(first)
			if !e.options.ContinueComments {
				// The same.
			} else if c, ok := d.commentOn(first-1, t.LineEnd(max(first-1, 0))); ok && c.block {
				ws = c.lead
			} else if c, ok := d.commentOn(first, t.LineEnd(first)); ok && !c.block {
				ws = c.lead
			}
			at, s, cursor = t.LineStart(first), ws+eol, len(ws)
		}
		return edit.Change{From: at, To: at, Text: s}, func(at int) edit.Range { return edit.Point(at + cursor) }
	})
	e.mode = Insert
}

func (e *Editor) deleteSelection() {
	if e.view.doc.hex != nil {
		e.deleteBytes(false)
		e.mode = Normal
		return
	}
	e.change(func(_ int, r edit.Range) (edit.Change, func(int) edit.Range) {
		return edit.Change{From: r.From(), To: r.To()}, edit.Point
	})
	e.mode = Normal
}

// changeSelection deletes the selection and goes to insert mode. Whole lines
// leave an empty one, to type in what replaces them.
func (e *Editor) changeSelection() {
	if e.view.doc.hex != nil {
		e.deleteBytes(true)
		e.mode = Insert
		return
	}
	t := e.view.doc.text
	whole := true
	for _, r := range e.view.sel.Ranges() {
		w := linesOf(t, r)
		whole = whole && !r.Empty() && w.From() == r.From() && w.To() == r.To() && endsLine(t.Text(t.PrevGrapheme(r.To()), r.To()))
	}
	e.change(func(_ int, r edit.Range) (edit.Change, func(int) edit.Range) {
		c := edit.Change{From: r.From(), To: r.To()}
		keep := 0
		if whole {
			c.To = t.PrevGrapheme(c.To)
			ws := leadingSpace(t, c.From, c.To)
			c.Text, keep = ws, len(ws)
		}
		return c, func(at int) edit.Range { return edit.Point(at + keep) }
	})
	e.mode = Insert
}

func endsLine(s string) bool { return strings.HasSuffix(s, "\n") }

func (e *Editor) yank(register rune) {
	v := e.view
	var values []string
	for _, r := range v.sel.Ranges() {
		s := v.doc.text.Text(r.From(), r.To())
		if h := v.doc.hex; h != nil {
			s = h.yanked(v.doc.text, r)
		} else if v.byLine && s != "" && !endsLine(s) {
			s += v.doc.eol // it is the last line, and goes in as one
		}
		values = append(values, s)
	}
	e.fail(e.registers.write(register, values))
}

func (e *Editor) yankAndSay(register rune) {
	e.say("yanked %d selection(s) to register %c", e.view.sel.Len(), register)
	e.yank(register)
	e.mode = Normal
}

type pastePlace int

const (
	pasteAfter pastePlace = iota
	pasteBefore
	pasteOver
)

func (e *Editor) pasteRegister(register rune, where pastePlace) {
	values, err := e.registers.read(register)
	if err != nil {
		e.fail(err)
		return
	}
	if len(values) == 0 {
		e.miss("register %c is empty", register)
		return
	}
	e.paste(values, where)
}

// paste puts in one value for each range, the last of them again if there are
// more ranges, and selects them. Values of whole lines go between lines.
func (e *Editor) paste(values []string, where pastePlace) {
	t, eol, n := e.view.doc.text, e.view.doc.eol, e.times()
	byLine := where != pasteOver && slices.ContainsFunc(values, endsLine)
	if h := e.view.doc.hex; h != nil { // where the end of a line can be a byte as any other
		byLine = byLine && !slices.ContainsFunc(values, func(s string) bool { return !isDump(h.layout, s) })
	}
	if !e.fits(values, n) {
		return
	}
	e.change(func(i int, r edit.Range) (edit.Change, func(int) edit.Range) {
		s := values[min(i, len(values)-1)]
		if e.view.doc.hex == nil {
			s = e.view.doc.withEnds(s)
		}
		if byLine && !endsLine(s) {
			s += eol // it goes between lines with the others, and not before what is there
		}
		s = strings.Repeat(s, n)
		c := edit.Change{From: r.From(), To: r.To()}
		skip, end := 0, len(s)
		switch {
		case where == pasteOver:
		case byLine:
			first, last := lines(t, r)
			first, last = e.view.head(first), e.view.foldEnd(last)
			c.From = t.LineStart(first)
			if where == pasteAfter {
				c.From = t.LineStart(last + 1)
				if last == t.Lines()-1 && t.LineStart(last) < t.Len() {
					// After a last line that has no end: give it one, and
					// leave the text without one as it was.
					s = eol + strings.TrimSuffix(strings.TrimSuffix(s, "\n"), "\r")
					skip, end = len(eol), len(s)
				}
			}
			c.To = c.From
		case where == pasteAfter:
			c.From = c.To
		default:
			c.To = c.From
		}
		c.Text = s
		return c, func(at int) edit.Range { return edit.Range{Anchor: at + skip, Head: at + end} }
	})
	e.mode = Normal
}

// mapGraphemes replaces each character of the selection but line ends.
func (e *Editor) mapGraphemes(f func(string) string) {
	if e.view.doc.hex != nil {
		e.mapBytes(f, false)
		return
	}
	t := e.view.doc.text
	e.change(func(_ int, r edit.Range) (edit.Change, func(int) edit.Range) {
		var sb strings.Builder
		for at := r.From(); at < r.To(); {
			next := t.NextGrapheme(at)
			// A range can end inside of a character, and what is after it stays.
			g, whole := t.Text(at, min(next, r.To())), t.Text(at, next)
			if endsLine(whole) {
				sb.WriteString(g)
			} else {
				sb.WriteString(f(g))
			}
			at = next
		}
		s := sb.String()
		return edit.Change{From: r.From(), To: r.To(), Text: s}, func(at int) edit.Range {
			return directed(edit.Range{Anchor: at, Head: at + len(s)}, r)
		}
	})
	e.mode = Normal
}

func switchCase(s string) string {
	if up := strings.ToUpper(s); up != s {
		return up
	}
	return strings.ToLower(s)
}

// selectedLines returns the lines that the selection is on, in order.
func (e *Editor) selectedLines() []int {
	var out []int
	for _, r := range e.view.sel.Ranges() {
		first, last := lines(e.view.doc.text, r)
		for line := first; line <= last; line++ {
			if len(out) == 0 || line > out[len(out)-1] {
				out = append(out, line)
			}
		}
	}
	return out
}

func (e *Editor) indentLines() {
	t, n, all := e.view.doc.text, e.times(), e.selectedLines()
	if n > 1 && e.tooMuch(n, len(all)*len(e.view.doc.indent)) {
		return
	}
	indent := strings.Repeat(e.view.doc.indent, n)
	var changes []edit.Change
	for _, line := range all {
		if !blank(t, line) {
			at := t.LineStart(line)
			changes = append(changes, edit.Change{From: at, To: at, Text: indent})
		}
	}
	e.changeLines(changes)
	e.mode = Normal
}

func (e *Editor) unindentLines() {
	t := e.view.doc.text
	width, tab := e.view.doc.IndentWidth(), e.view.doc.TabWidth()
	var changes []edit.Change
	for _, line := range e.selectedLines() {
		at := t.LineStart(line)
		ws, n, col := leadingSpace(t, at, t.LineEnd(line)), 0, 0
		for n < len(ws) && col < width*e.times() {
			col += CellWidth(ws[n:n+1], col, tab)
			n++
		}
		if n > 0 {
			changes = append(changes, edit.Change{From: at, To: at + n})
		}
	}
	e.changeLines(changes)
	e.mode = Normal
}

// joinLines joins the lines of each range, or its line and the next.
func (e *Editor) joinLines() {
	t := e.view.doc.text
	var joins []int // the lines that the next one is to be joined to
	done := -1
	for _, r := range e.view.sel.Ranges() {
		first, last := lines(t, r)
		for line := max(first, done+1); line < max(last, first+1) && line < lastLine(t); line++ {
			joins, done = append(joins, line), line
		}
	}
	var changes []edit.Change
	for i := 0; i < len(joins); {
		line := joins[i]
		end, to := t.LineEnd(line), 0
		blank := true
		// Blank lines go with the one after them, or it would be joined to nothing.
		for ; blank && i < len(joins) && joins[i] == line; i, line = i+1, line+1 {
			next := t.LineStart(line + 1)
			to = next + len(leadingSpace(t, next, t.LineEnd(line+1)))
			blank = to == t.LineEnd(line+1)
		}
		s := " "
		if blank || end == t.LineStart(t.Line(end)) {
			s = "" // nothing to keep apart
		}
		changes = append(changes, edit.Change{From: end, To: to, Text: s})
	}
	e.changeLines(changes)
	e.mode = Normal
}

// travel goes to another state of the document, as many times as the count.
func (e *Editor) travel(none string, f func(*edit.History) (edit.Transaction, bool)) {
	d := e.view.doc
	for range e.times() {
		was := d.history.At()
		t, ok := f(&d.history)
		for ok {
			e.put(t)
			if d.hex == nil || d.hex.reread(d.text) {
				break
			}
			t, ok = f(&d.history) // half a byte was typed there, which is no state to be in
		}
		d.travelled(was)
		if !ok {
			e.travelTo(was)
			e.miss("%s", none)
			return
		}
	}
	e.view.doc.detectLineEnding() // which can have been changed as well
	if e.mode == Select {
		e.mode = Normal
	}
}

// travelTo goes to a revision of the document.
func (e *Editor) travelTo(n int) {
	d := e.view.doc
	was := d.history.At()
	t, ok := d.history.Goto(n)
	if !ok {
		return
	}
	e.put(t)
	d.travelled(was)
	d.detectLineEnding()
	if d.hex == nil || d.hex.reread(d.text) {
		return
	}
	if t, ok = d.history.Goto(was); ok {
		e.put(t)
		d.hex.reread(d.text)
	}
	e.fail(errors.New("half a byte was typed there: choose the step before or after"))
}

// insertText puts text in at every cursor.
func (e *Editor) insertText(s string) { e.insertEach([]string{s}) }

// insertEach puts one value in at each cursor, and the last of them at any
// that are left.
func (e *Editor) insertEach(values []string) {
	if !e.fits(values, 1) {
		return
	}
	if d := e.view.doc; d.hex == nil {
		values = slices.Clone(values) // which can be those of a register
		for i, s := range values {
			values[i] = d.withEnds(s)
		}
	}
	e.change(func(i int, r edit.Range) (edit.Change, func(int) edit.Range) {
		return insertAt(r, r.Head, values[min(i, len(values)-1)])
	})
}

// insertAt replaces the text from an offset to the cursor of r. What is typed
// joins a range that the cursor is at the end of, and stays out of one that
// it is at the start of.
func insertAt(r edit.Range, from int, s string) (edit.Change, func(int) edit.Range) {
	return edit.Change{From: from, To: r.Head, Text: s}, func(at int) edit.Range {
		head := at + len(s)
		switch {
		case r.Empty():
			return edit.Point(head)
		case r.Backward():
			return edit.Range{Anchor: head + r.Len(), Head: head}
		}
		return edit.Range{Anchor: at - (from - min(r.Anchor, from)), Head: head}
	}
}

// deleteTo deletes the text between each cursor and where f says.
func (e *Editor) deleteTo(f func(t text.Rope, at int) int) {
	e.deleteAround(func(t text.Rope, at int) (int, int) { return f(t, at), at })
}

// deleteAround deletes the text that f gives both ends of for each cursor.
func (e *Editor) deleteAround(f func(t text.Rope, at int) (int, int)) {
	t := e.view.doc.text
	var changes []edit.Change
	done := 0
	for _, r := range e.view.sel.Ranges() {
		a, b := f(t, r.Head)
		if a > b {
			a, b = b, a
		}
		// Two cursors can be so near that both would delete the same.
		if a = max(a, done); a < b {
			changes = append(changes, edit.Change{From: a, To: b})
			done = b
		}
	}
	e.changeLines(changes)
}

// deleteBackward deletes a character, a whole level of indentation made of
// spaces, or both characters of a pair with nothing in it.
func (e *Editor) deleteBackward() {
	level := e.view.doc.indent
	e.deleteAround(func(t text.Rope, at int) (int, int) {
		start := t.LineStart(t.Line(at))
		ws := leadingSpace(t, start, at)
		if level[0] == ' ' && at > start && len(ws) == at-start && strings.Trim(ws, " ") == "" {
			return at - ((len(ws)-1)%len(level) + 1), at
		}
		if e.emptyPair(t, at) {
			return at - 1, at + 1
		}
		return t.PrevGrapheme(at), at
	})
}
