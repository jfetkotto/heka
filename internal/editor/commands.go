package editor

import (
	"errors"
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
		{"move_line_down", "Move down", func(e *Editor) { e.moveLines(e.view, e.times()) }},
		{"move_line_up", "Move up", func(e *Editor) { e.moveLines(e.view, -e.times()) }},
		{"next_word_start", "Move to the start of the next word", word(wordMotion{starts: true})},
		{"next_word_end", "Move to the end of the next word", word(wordMotion{})},
		{"prev_word_start", "Move to the start of the previous word", word(wordMotion{back: true})},
		{"next_long_word_start", "Move to the start of the next WORD", word(wordMotion{starts: true, long: true})},
		{"next_long_word_end", "Move to the end of the next WORD", word(wordMotion{long: true})},
		{"prev_long_word_start", "Move to the start of the previous WORD", word(wordMotion{back: true, long: true})},
		{"find_char", "Move to the next occurrence of a character", find(false, false)},
		{"find_till_char", "Move till the next occurrence of a character", find(false, true)},
		{"find_char_back", "Move to the previous occurrence of a character", find(true, false)},
		{"find_till_char_back", "Move till the previous occurrence of a character", find(true, true)},
		{"repeat_find", "Repeat the last move to a character", func(e *Editor) {
			if e.findLast != nil {
				e.findLast(e)
			}
		}},
		{"goto_line_start", "Go to the start of the line", move(func(t text.Rope, at, _ int) int { return t.LineStart(t.Line(at)) })},
		{"goto_line_end", "Go to the end of the line", (*Editor).gotoLineEnd},
		{"goto_first_nonblank", "Go to the first character of the line that is not a space", move(func(t text.Rope, at, _ int) int {
			line := t.Line(at)
			return t.LineStart(line) + len(leadingSpace(t, t.LineStart(line), t.LineEnd(line)))
		})},
		{"goto_file_start", "Go to the start of the file, or to the line of the count", func(e *Editor) { e.gotoLine(max(e.count, 1)) }},
		{"goto_line", "Go to the line of the count", func(e *Editor) {
			if e.count > 0 {
				e.gotoLine(e.count)
			}
		}},
		{"goto_last_line", "Go to the last line", func(e *Editor) { e.gotoLine(lastLine(e.view.doc.text) + 1) }},
		{"goto_last_position", "Go to where the cursor was when the file was last closed", func(e *Editor) {
			if d := e.view.doc; d.hasLast {
				e.setSelection(e.view, edit.Select(0, e.moveTo(d.text, e.view.sel.Primary(), d.last.Primary().Head)))
			} else {
				e.fail(errors.New("it is not known where the cursor was last"))
			}
		}},
		{"goto_window_top", "Go to the top of the window", func(e *Editor) { e.gotoWindow(0) }},
		{"goto_window_centre", "Go to the centre of the window", func(e *Editor) { e.gotoWindow(e.view.height / 2) }},
		{"goto_window_bottom", "Go to the bottom of the window", func(e *Editor) { e.gotoWindow(e.view.height - 1) }},
		{"next_paragraph", "Go to the next paragraph", func(e *Editor) { e.moveParagraph(nextParagraph) }},
		{"previous_paragraph", "Go to the previous paragraph", func(e *Editor) { e.moveParagraph(prevParagraph) }},
		{"half_page_down", "Move half a page down", func(e *Editor) { e.page(e.view, half(e.view)*e.times()) }},
		{"half_page_up", "Move half a page up", func(e *Editor) { e.page(e.view, -half(e.view)*e.times()) }},
		{"page_down", "Move a page down", func(e *Editor) { e.page(e.view, page(e.view)*e.times()) }},
		{"page_up", "Move a page up", func(e *Editor) { e.page(e.view, -page(e.view)*e.times()) }},
		{"scroll_down", "Scroll down", func(e *Editor) { e.scroll(e.view, e.times()) }},
		{"scroll_up", "Scroll up", func(e *Editor) { e.scroll(e.view, -e.times()) }},
		{"align_view_centre", "Scroll the cursor to the centre", func(e *Editor) { e.align(e.view.height / 2) }},
		{"align_view_top", "Scroll the cursor to the top", func(e *Editor) { e.align(0) }},
		{"align_view_bottom", "Scroll the cursor to the bottom", func(e *Editor) { e.align(e.view.height - 1) }},

		{"next_buffer", "Go to the next buffer", func(e *Editor) { e.cycle(e.times()) }},
		{"previous_buffer", "Go to the previous buffer", func(e *Editor) { e.cycle(-e.times()) }},
		{"last_accessed_buffer", "Go to the buffer shown before this one", func(e *Editor) {
			if !slices.Contains(e.docs, e.last) {
				e.fail(errors.New("there is no other buffer"))
				return
			}
			e.show(e.last)
		}},

		{"vsplit", "Split the view side by side", func(e *Editor) { e.fail(e.splitView(true)) }},
		{"hsplit", "Split the view one above the other", func(e *Editor) { e.fail(e.splitView(false)) }},
		{"close_view", "Close the view", func(e *Editor) { e.fail(e.closeView()) }},
		{"close_other_views", "Close all other views", (*Editor).closeOthers},
		{"next_view", "Go to the next view", (*Editor).focusNext},
		{"view_left", "Go to the view on the left", func(e *Editor) { e.focusTowards(-1, 0) }},
		{"view_right", "Go to the view on the right", func(e *Editor) { e.focusTowards(1, 0) }},
		{"view_up", "Go to the view above", func(e *Editor) { e.focusTowards(0, -1) }},
		{"view_down", "Go to the view below", func(e *Editor) { e.focusTowards(0, 1) }},

		{"select_mode", "Make motions extend the selection, or stop doing so", func(e *Editor) {
			if e.mode == Select {
				e.mode = Normal
			} else {
				e.mode = Select
			}
		}},
		{"normal_mode", "Go to normal mode", func(e *Editor) {
			if e.mode == Insert {
				e.endWord()
				e.endFill()
			}
			e.mode = Normal
		}},
		{"extend_line_below", "Select the line, or one more", (*Editor).extendLine},
		{"extend_to_line_bounds", "Extend the selection to whole lines", func(e *Editor) {
			e.transform(func(t text.Rope, r edit.Range) edit.Range { return directed(linesOf(t, r), r) })
		}},
		{"select_all", "Select the whole file", func(e *Editor) {
			e.setSelection(e.view, edit.Select(0, edit.Range{Head: e.view.doc.text.Len()}))
		}},
		{"select_regex", "Select all matches of a regex in the selection", func(e *Editor) { e.promptSelect(false) }},
		{"split_selection", "Split the selection at matches of a regex", func(e *Editor) { e.promptSelect(true) }},
		{"split_selection_on_newline", "Split the selection at line ends", (*Editor).splitLines},
		{"copy_selection_on_next_line", "Add a selection on the next line", func(e *Editor) { e.copySelection(1) }},
		{"copy_selection_on_prev_line", "Add a selection on the previous line", func(e *Editor) { e.copySelection(-1) }},
		{"keep_primary_selection", "Keep only the primary selection", func(e *Editor) { e.setSelection(e.view, e.view.sel.OnlyPrimary()) }},
		{"remove_primary_selection", "Remove the primary selection", func(e *Editor) {
			e.setSelection(e.view, e.view.sel.Remove(e.view.sel.PrimaryIndex()))
		}},
		{"collapse_selection", "Collapse the selection to the cursor", func(e *Editor) {
			e.transform(func(t text.Rope, r edit.Range) edit.Range { return edit.Point(r.Cursor(t)) })
		}},
		{"flip_selections", "Swap the cursor and the anchor", func(e *Editor) {
			e.transform(func(_ text.Rope, r edit.Range) edit.Range { return r.Flip() })
		}},
		{"ensure_selections_forward", "Put the cursor at the end of the selection", func(e *Editor) {
			e.transform(func(_ text.Rope, r edit.Range) edit.Range { return edit.Range{Anchor: r.From(), Head: r.To()} })
		}},
		{"rotate_selections_forward", "Make the next selection the primary", func(e *Editor) { e.setSelection(e.view, e.view.sel.Rotate(e.times())) }},
		{"rotate_contents_forward", "Move the text of each selection to the next one", func(e *Editor) { e.rotateContents(e.times()) }},
		{"rotate_contents_backward", "Move the text of each selection to the previous one", func(e *Editor) { e.rotateContents(-e.times()) }},
		{"rotate_selections_backward", "Make the previous selection the primary", func(e *Editor) { e.setSelection(e.view, e.view.sel.Rotate(-e.times())) }},
		{"trim_selections", "Leave spaces at the ends out of the selection", (*Editor).trim},

		{"expand_selection", "Expand the selection to the syntax around it", (*Editor).expand},
		{"shrink_selection", "Shrink the selection to the syntax in it", (*Editor).shrink},
		{"select_next_sibling", "Select the syntax after the selection", func(e *Editor) { e.sibling(false) }},
		{"select_prev_sibling", "Select the syntax before the selection", func(e *Editor) { e.sibling(true) }},
		{"match_brackets", "Go to the matching bracket", (*Editor).matchBracket},
		{"select_textobject_around", "Select around an object", func(e *Editor) { e.selectObject(true) }},
		{"select_textobject_inside", "Select inside an object", func(e *Editor) { e.selectObject(false) }},
		{"surround_add", "Put a pair around the selection", (*Editor).surroundAdd},
		{"surround_replace", "Replace the pair around the selection", (*Editor).surroundReplace},
		{"surround_delete", "Delete the pair around the selection", (*Editor).surroundDelete},

		{"insert_mode", "Insert before the selection", func(e *Editor) {
			e.enterInsert(func(_ text.Rope, r edit.Range) edit.Range { return edit.Range{Anchor: r.To(), Head: r.From()} })
		}},
		{"append_mode", "Insert after the selection", func(e *Editor) {
			e.enterInsert(func(_ text.Rope, r edit.Range) edit.Range { return edit.Range{Anchor: r.From(), Head: r.To()} })
		}},
		{"insert_at_line_start", "Insert at the start of the line", func(e *Editor) {
			e.enterInsert(func(t text.Rope, r edit.Range) edit.Range {
				line := t.Line(r.Cursor(t))
				return edit.Point(t.LineStart(line) + len(leadingSpace(t, t.LineStart(line), t.LineEnd(line))))
			})
		}},
		{"insert_at_line_end", "Insert at the end of the line", func(e *Editor) {
			e.enterInsert(func(t text.Rope, r edit.Range) edit.Range { return edit.Point(t.LineEnd(t.Line(r.Cursor(t)))) })
		}},
		{"open_below", "Open a line below and insert there", func(e *Editor) { e.openLine(false) }},
		{"open_above", "Open a line above and insert there", func(e *Editor) { e.openLine(true) }},
		{"delete_selection", "Delete the selection", func(e *Editor) { e.yank(e.registers.take()); e.deleteSelection() }},
		{"delete_selection_noyank", "Delete the selection without yanking it", func(e *Editor) { e.deleteSelection() }},
		{"change_selection", "Delete the selection and insert", func(e *Editor) { e.yank(e.registers.take()); e.changeSelection() }},
		{"change_selection_noyank", "Delete the selection without yanking it, and insert", func(e *Editor) { e.changeSelection() }},
		{"yank", "Yank the selection", func(e *Editor) { e.yankAndSay(e.registers.take()) }},
		{"yank_to_clipboard", "Yank the selection to the clipboard", func(e *Editor) { e.yankAndSay(clipboardRegister) }},
		{"paste_after", "Paste after the selection", func(e *Editor) { e.pasteRegister(e.registers.take(), pasteAfter) }},
		{"paste_before", "Paste before the selection", func(e *Editor) { e.pasteRegister(e.registers.take(), pasteBefore) }},
		{"replace_with_yanked", "Replace the selection with yanked text", func(e *Editor) { e.pasteRegister(e.registers.take(), pasteOver) }},
		{"paste_clipboard_after", "Paste the clipboard after the selection", func(e *Editor) { e.pasteRegister(clipboardRegister, pasteAfter) }},
		{"paste_clipboard_before", "Paste the clipboard before the selection", func(e *Editor) { e.pasteRegister(clipboardRegister, pasteBefore) }},
		{"replace_with_clipboard", "Replace the selection with the clipboard", func(e *Editor) { e.pasteRegister(clipboardRegister, pasteOver) }},
		{"select_register", "Choose the register for the next command", func(e *Editor) {
			e.onChar, e.charHints = func(c rune) { e.registers.chosen = c }, e.registerHints(true)
		}},
		{"register_picker", "See what is in the registers, and choose one to paste or play", (*Editor).pickRegister},
		{"replace", "Replace every character of the selection", func(e *Editor) {
			e.onChar = func(c rune) {
				s := string(c)
				if c == '\n' {
					s = e.view.doc.eol
				}
				e.mapGraphemes(func(string) string { return s })
			}
		}},
		{"switch_case", "Switch the case of the selection", func(e *Editor) { e.mapGraphemes(switchCase) }},
		{"switch_to_lowercase", "Make the selection lower case", func(e *Editor) { e.mapGraphemes(strings.ToLower) }},
		{"switch_to_uppercase", "Make the selection upper case", func(e *Editor) { e.mapGraphemes(strings.ToUpper) }},
		{"format_selections", "Lay out the selected lines as the language has it", (*Editor).formatSelections},
		{"indent", "Indent the lines", (*Editor).indentLines},
		{"unindent", "Take a level of indentation off the lines", (*Editor).unindentLines},
		{"increment", "Add to the number", func(e *Editor) { e.increment(e.times()) }},
		{"decrement", "Subtract from the number", func(e *Editor) { e.increment(-e.times()) }},
		{"accept_inlay_hints", "Write the inlay hints in the selection into the text", (*Editor).acceptInlayHints},
		{"toggle_comments", "Make the lines comments, or take that away", (*Editor).toggleComments},
		{"join_selections", "Join the lines", (*Editor).joinLines},
		{"repeat_change", "Make the last change again", (*Editor).repeatChange},
		{"record_macro", "Record what is typed, or stop doing so", (*Editor).recordMacro},
		{"replay_macro", "Type what was recorded", (*Editor).replayMacro},
		{"undo", "Undo", func(e *Editor) { e.travel("there is nothing to undo", (*edit.History).Undo) }},
		{"redo", "Redo", func(e *Editor) { e.travel("there is nothing to redo", (*edit.History).Redo) }},
		{"earlier", "Go to the state before this one in time", func(e *Editor) {
			n := e.times()
			e.count = 0
			e.travel("this is the earliest state", func(h *edit.History) (edit.Transaction, bool) { return h.Earlier(n) })
		}},
		{"later", "Go to the state after this one in time", func(e *Editor) {
			n := e.times()
			e.count = 0
			e.travel("this is the latest state", func(h *edit.History) (edit.Transaction, bool) { return h.Later(n) })
		}},

		{"search", "Search for a regex", func(e *Editor) { e.promptSearch(false) }},
		{"search_back", "Search backwards for a regex", func(e *Editor) { e.promptSearch(true) }},
		{"search_next", "Go to the next match", func(e *Editor) { e.searchAgain(false) }},
		{"search_prev", "Go to the previous match", func(e *Editor) { e.searchAgain(true) }},
		{"search_selection", "Search for the selected text", (*Editor).searchSelection},
		{"file_picker", "Choose a file of the project to open", func(e *Editor) { e.pickFileFrom(true) }},
		{"file_picker_in_current_directory", "Choose a file below the working directory to open", func(e *Editor) { e.pickFileFrom(false) }},
		{"buffer_picker", "Choose an open buffer", (*Editor).pickBuffer},
		{"undo_picker", "Choose from all the states the text has been in, undone ones too", (*Editor).pickUndo},
		{"recent_files", "Choose a file that was open before", (*Editor).pickRecent},
		{"global_search", "Search the files of the project for a regex", (*Editor).grep},
		{"jump_backward", "Go back to where the view was before a jump", func(e *Editor) { e.goBack(e.times()) }},
		{"jump_forward", "Go forward again after going back", func(e *Editor) { e.goBack(-e.times()) }},
		{"save_jump", "Add this place to the jumps", func(e *Editor) { e.view.jumps.push(e.here()); e.say("added to the jumps") }},
		{"jump_picker", "Choose a jump to go back to", (*Editor).pickJump},
		{"goto_word", "Go to a word in sight by typing the letters shown on it", (*Editor).gotoWord},
		{"goto_definition", "Go to where this is defined", func(e *Editor) { e.gotoAnswer("definition", "definition", "Definitions", nil) }},
		{"goto_declaration", "Go to where this is declared", func(e *Editor) { e.gotoAnswer("declaration", "declaration", "Declarations", nil) }},
		{"goto_type_definition", "Go to where the type of this is defined", func(e *Editor) { e.gotoAnswer("typeDefinition", "type definition", "Type definitions", nil) }},
		{"goto_implementation", "Go to what implements this", func(e *Editor) { e.gotoAnswer("implementation", "implementation", "Implementations", nil) }},
		{"goto_references", "Choose from where this is used", func(e *Editor) {
			e.gotoAnswer("references", "reference", "References", map[string]any{"context": map[string]any{"includeDeclaration": true}})
		}},
		{"hover", "Show what this is", (*Editor).showHover},
		{"goto_next_diagnostic", "Go to the next error, or whatever else was found", func(e *Editor) { e.gotoDiagnostic(false) }},
		{"goto_prev_diagnostic", "Go to the previous error, or whatever else was found", func(e *Editor) { e.gotoDiagnostic(true) }},
		{"goto_last_diagnostic", "Go to the last error, or whatever else was found", func(e *Editor) { e.gotoEndDiagnostic(true) }},
		{"goto_first_diagnostic", "Go to the first error, or whatever else was found", func(e *Editor) { e.gotoEndDiagnostic(false) }},
		{"diagnostics_picker", "Choose from the errors and warnings in this file", (*Editor).pickDiagnostic},
		{"workspace_diagnostics_picker", "Choose from the errors and warnings in the project", (*Editor).pickProjectDiagnostic},
		{"symbol_picker", "Choose a symbol of this file", (*Editor).pickSymbol},
		{"workspace_symbol_picker", "Choose a symbol of the project", (*Editor).pickWorkspaceSymbol},
		{"set_mark", "Mark this place with a character", func(e *Editor) { e.onChar = e.setMark }},
		{"goto_mark", "Go to the place marked with a character", func(e *Editor) { e.onChar, e.charHints = e.goToMark, e.markHints() }},
		{"remove_mark", "Remove the mark on this line, the last set if there are several", (*Editor).removeMarkHere},
		{"mark_picker", "Choose a mark to go to", (*Editor).pickMark},
		{"command_palette", "Choose a command", (*Editor).pickCommand},
		{"command_mode", "Type a command", (*Editor).promptCommand},
		{"suspend", "Suspend the editor", func(e *Editor) { e.suspend = true }},

		{"insert_newline", "Insert a line end", (*Editor).insertNewline},
		{"insert_tab", "Go to the next stop of a snippet, or insert a level of indentation", func(e *Editor) {
			if !e.nextStop(1) {
				e.insertText(e.view.doc.indent)
			}
		}},
		{"prev_snippet_stop", "Go back to the previous stop of a snippet", func(e *Editor) { e.nextStop(-1) }},
		{"select_uses", "Select all uses in this file of what is at the cursor", (*Editor).selectUses},
		{"write_colour", "Choose another way to write the colour at the cursor", (*Editor).writeColour},
		{"goto_file", "Open the file or web page named at the cursor", (*Editor).gotoFile},
		{"goto_hint", "Go to what the inlay hint beside the cursor is about", (*Editor).gotoHint},
		{"callers", "Show what calls the function at the cursor, and what calls that", func(e *Editor) { e.pickHierarchy(callers) }},
		{"calls", "Show what the function at the cursor calls, and what that calls", func(e *Editor) { e.pickHierarchy(callees) }},
		{"supertypes", "Show what the type at the cursor is made from or stands for", func(e *Editor) { e.pickHierarchy(supers) }},
		{"subtypes", "Show what is made from the type at the cursor, or stands for it", func(e *Editor) { e.pickHierarchy(subs) }},
		{"goto_next_hunk", "Go to the next change since the last commit", func(e *Editor) { e.gotoHunk(false) }},
		{"goto_prev_hunk", "Go to the previous change since the last commit", func(e *Editor) { e.gotoHunk(true) }},
		{"stage_hunk", "Stage the changes here, for the next commit", func(e *Editor) { e.fail(e.stageHunks(false)) }},
		{"unstage_hunk", "Unstage the changes here", func(e *Editor) { e.fail(e.stageHunks(true)) }},
		{"changes_picker", "Show all changes, to stage and commit them", (*Editor).pickChange},
		{"commit", "Write the message for what is staged, and commit it", (*Editor).startCommit},
		{"blame_line", "Show the commit that the line is from, and again for the one before", func(e *Editor) { e.fail(e.blame()) }},
		{"file_history", "Show all commits that changed the file, on every branch", func(e *Editor) { e.fail(e.pickHistory()) }},
		{"diff_view", "Compare the file to the last commit side by side, or stop that", func(e *Editor) { e.fail(e.compareCommitted()) }},
		{"reset_hunk", "Undo the changes here that are not staged", func(e *Editor) { e.fail(e.resetHunks()) }},
		{"toggle_fold", "Close the fold at the cursor, or open it", (*Editor).toggleFold},
		{"open_fold", "Open the fold at the cursor", func(e *Editor) { e.openFold(false) }},
		{"close_fold", "Close the fold at the cursor", func(e *Editor) { e.closeFold(false) }},
		{"open_folds_inside", "Open the fold at the cursor and all in it", func(e *Editor) { e.openFold(true) }},
		{"close_folds_inside", "Close the fold at the cursor and all in it", func(e *Editor) { e.closeFold(true) }},
		{"open_all_folds", "Open all folds", (*Editor).openAllFolds},
		{"close_all_folds", "Close all folds", (*Editor).closeAllFolds},
		{"goto_next_fold", "Go to the next fold", func(e *Editor) { e.gotoFold(false) }},
		{"goto_prev_fold", "Go to the previous fold", func(e *Editor) { e.gotoFold(true) }},
		{"mark_fold", "Put markers of a fold around the selected lines", (*Editor).markFold},
		{"goto_related", "Go to what has to do with the error at the cursor", (*Editor).gotoRelated},
		{"rename_symbol", "Give what is at the cursor another name, wherever it is used", (*Editor).renameSymbol},
		{"code_action", "Choose from what the language server can do here, such as to mend an error", (*Editor).pickAction},
		{"completion", "Show what the word at the cursor can become", func(e *Editor) { e.complete("", true) }},
		{"insert_register", "Insert the contents of a register", func(e *Editor) {
			e.charHints = e.registerHints(false)
			e.onChar = func(c rune) {
				if values := e.registers.read(c); len(values) > 0 {
					e.insertEach(values)
				}
			}
		}},
		{"commit_undo_checkpoint", "Make what is typed from here a new step to undo", func(e *Editor) { e.view.doc.history.Checkpoint() }},
		{"delete_char_backward", "Delete the character before the cursor", func(e *Editor) { e.deleteBackward() }},
		{"delete_char_forward", "Delete the character after the cursor", func(e *Editor) {
			e.deleteTo(func(t text.Rope, at int) int { return t.NextGrapheme(at) })
		}},
		{"delete_word_backward", "Delete the word before the cursor", func(e *Editor) {
			e.deleteTo(func(t text.Rope, at int) int {
				start := t.LineStart(t.Line(at))
				if at == start {
					return t.PrevGrapheme(at)
				}
				return start + wordStart(t.Text(start, at), at-start)
			})
		}},
		{"delete_word_forward", "Delete the word after the cursor", func(e *Editor) {
			e.deleteTo(func(t text.Rope, at int) int { return moveWord(t, edit.Point(at), wordMotion{}, 1).Head })
		}},
		{"kill_to_line_start", "Delete to the start of the line", func(e *Editor) {
			e.deleteTo(func(t text.Rope, at int) int {
				if start := t.LineStart(t.Line(at)); start < at {
					return start
				}
				return t.PrevGrapheme(at)
			})
		}},
		{"kill_to_line_end", "Delete to the end of the line", func(e *Editor) {
			e.deleteTo(func(t text.Rope, at int) int {
				if end := t.LineEnd(t.Line(at)); end > at {
					return end
				}
				return t.NextGrapheme(at)
			})
		}},
	}
	for _, k := range objectKinds {
		commandList = append(commandList,
			Command{"goto_next_" + k.name, "Go to the next " + k.name, func(e *Editor) { e.gotoObject(k.name, false) }},
			Command{"goto_prev_" + k.name, "Go to the previous " + k.name, func(e *Editor) { e.gotoObject(k.name, true) }})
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
			found := false
			e.transform(func(t text.Rope, r edit.Range) edit.Range {
				cur := r.Cursor(t)
				to, ok := findChar(t, cur, c, back, till, n)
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
				e.say("%q was not found", c)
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
	off := min(scrollOff, max(v.height-1, 0)/2)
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
	v.scrollTo(v.rowIn(v.doc.text.Line(e.cursor(v))) - row)
}

func (e *Editor) moveParagraph(f func(t text.Rope, line, n int) int) {
	n := e.times()
	e.transform(func(t text.Rope, r edit.Range) edit.Range {
		cur := r.Cursor(t)
		line := t.Line(cur)
		if t.LineStart(line) < cur && f(t, line, 1) < line {
			line++ // the start of this paragraph comes first
		}
		to := t.LineStart(f(t, line, n))
		if e.mode == Select {
			return edit.Range{Anchor: r.Anchor, Head: to}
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
	t := v.doc.text
	for range e.times() {
		ranges := slices.Clone(v.sel.Ranges())
		primary := v.sel.PrimaryIndex()
		for i, r := range v.sel.Ranges() {
			first, last := lines(t, r)
			if first != last {
				continue // a selection of several lines has no copy to make
			}
			from, to := Column(t, r.From()), Column(t, r.From())
			if !r.Empty() {
				to = Column(t, t.PrevGrapheme(r.To()))
			}
			for line := first + step; line >= 0 && line <= lastLine(t); line += step {
				a, b := atColumn(t, line, from), atColumn(t, line, to)
				if Column(t, a) != from && t.LineEnd(line) == a {
					continue
				}
				if t.LineEnd(line) == b && Column(t, b) != to {
					continue
				}
				c := directed(edit.Range{Anchor: a, Head: t.NextGrapheme(b)}, r)
				if i == v.sel.PrimaryIndex() {
					primary = len(ranges)
				}
				ranges = append(ranges, c)
				break
			}
		}
		e.setSelection(v, edit.Select(primary, ranges...))
	}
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
	v, d := e.view, e.view.doc
	t, eol := d.text, d.eol
	e.change(func(_ int, r edit.Range) (edit.Change, func(int) edit.Range) {
		first, last := lines(t, r)
		first, last = v.head(first), v.foldEnd(last)
		ws := d.indentBelow(last)
		at, s, cursor := t.LineEnd(last), eol+ws, len(eol)+len(ws)
		if above {
			ws = d.indentAbove(first)
			at, s, cursor = t.LineStart(first), ws+eol, len(ws)
		}
		return edit.Change{From: at, To: at, Text: s}, func(at int) edit.Range { return edit.Point(at + cursor) }
	})
	e.mode = Insert
}

func (e *Editor) deleteSelection() {
	e.change(func(_ int, r edit.Range) (edit.Change, func(int) edit.Range) {
		return edit.Change{From: r.From(), To: r.To()}, edit.Point
	})
	e.mode = Normal
}

// changeSelection deletes the selection and goes to insert mode. Whole lines
// leave an empty one, to type in what replaces them.
func (e *Editor) changeSelection() {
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
		values = append(values, v.doc.text.Text(r.From(), r.To()))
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
	values := e.registers.read(register)
	if len(values) == 0 {
		e.say("register %c is empty", register)
		return
	}
	e.paste(values, where)
}

// paste puts in one value for each range, the last of them again if there are
// more ranges, and selects them. Values of whole lines go between lines.
func (e *Editor) paste(values []string, where pastePlace) {
	t, eol, n := e.view.doc.text, e.view.doc.eol, e.times()
	byLine := where != pasteOver && slices.ContainsFunc(values, endsLine)
	e.change(func(i int, r edit.Range) (edit.Change, func(int) edit.Range) {
		s := strings.Repeat(values[min(i, len(values)-1)], n)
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
	t := e.view.doc.text
	e.change(func(_ int, r edit.Range) (edit.Change, func(int) edit.Range) {
		var sb strings.Builder
		for at := r.From(); at < r.To(); {
			next := t.NextGrapheme(at)
			if g := t.Text(at, next); endsLine(g) {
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
	t := e.view.doc.text
	var changes []edit.Change
	for _, line := range e.selectedLines() {
		if !blank(t, line) {
			at := t.LineStart(line)
			changes = append(changes, edit.Change{From: at, To: at, Text: strings.Repeat(e.view.doc.indent, e.times())})
		}
	}
	e.changeLines(changes)
	e.mode = Normal
}

func (e *Editor) unindentLines() {
	t := e.view.doc.text
	width := tabWidth
	if ind := e.view.doc.indent; ind[0] == ' ' {
		width = len(ind)
	}
	var changes []edit.Change
	for _, line := range e.selectedLines() {
		at := t.LineStart(line)
		ws, n, col := leadingSpace(t, at, t.LineEnd(line)), 0, 0
		for n < len(ws) && col < width*e.times() {
			col += CellWidth(ws[n:n+1], col)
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
	var changes []edit.Change
	done := -1
	for _, r := range e.view.sel.Ranges() {
		first, last := lines(t, r)
		for line := max(first, done+1); line < max(last, first+1) && line < lastLine(t); line++ {
			done = line
			end, next := t.LineEnd(line), t.LineStart(line+1)
			to := next + len(leadingSpace(t, next, t.LineEnd(line+1)))
			s := " "
			if to == t.LineEnd(line+1) || end == t.LineStart(line) {
				s = "" // nothing to keep apart
			}
			changes = append(changes, edit.Change{From: end, To: to, Text: s})
		}
	}
	e.changeLines(changes)
	e.mode = Normal
}

// travel goes to another state of the document, as many times as the count.
func (e *Editor) travel(none string, f func(*edit.History) (edit.Transaction, bool)) {
	for range e.times() {
		t, ok := f(&e.view.doc.history)
		if !ok {
			e.say("%s", none)
			return
		}
		e.put(t)
	}
	if e.mode == Select {
		e.mode = Normal
	}
}

// insertText puts text in at every cursor.
func (e *Editor) insertText(s string) { e.insertEach([]string{s}) }

// insertEach puts one value in at each cursor, and the last of them at any
// that are left.
func (e *Editor) insertEach(values []string) {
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
