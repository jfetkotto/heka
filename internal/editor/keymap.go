package editor

import (
	"fmt"
	"strings"

	"github.com/jfetkotto/heka/internal/term"
)

// keyNode is a place in a tree of keys: either a command, or more keys.
type keyNode struct {
	command *Command
	next    map[term.Key]*keyNode
	order   []term.Key // of next, as they were bound
	name    string     // what the keys in next are for, or ""
}

// groups are the names of keys that others follow, for the hints.
var groups = map[string]string{"space g": "Git"}

// bind makes a sequence of keys, with spaces between them, run a command.
func (n *keyNode) bind(keys, command string) error {
	c, ok := commands[command]
	if !ok {
		return fmt.Errorf("no such command: %s", command)
	}
	names := strings.Fields(keys)
	for i, name := range names {
		k, err := term.ParseKey(name)
		if err != nil {
			return err
		}
		if n.next == nil {
			n.next, n.command = map[term.Key]*keyNode{}, nil
		}
		n = n.add(k)
		n.name = groups[strings.Join(names[:i+1], " ")]
	}
	n.command, n.next, n.order = c, nil, nil
	return nil
}

// normalKeys are the keys of normal and select mode. Motions look at the
// mode themselves, so that the two need not be kept alike by hand.
var normalKeys = [][2]string{
	{"h", "move_char_left"}, {"left", "move_char_left"},
	{"l", "move_char_right"}, {"right", "move_char_right"},
	{"j", "move_line_down"}, {"down", "move_line_down"},
	{"k", "move_line_up"}, {"up", "move_line_up"},
	{"w", "next_word_start"}, {"b", "prev_word_start"}, {"e", "next_word_end"},
	{"W", "next_long_word_start"}, {"B", "prev_long_word_start"}, {"E", "next_long_word_end"},
	{"f", "find_char"}, {"t", "find_till_char"}, {"F", "find_char_back"}, {"T", "find_till_char_back"},
	{"A-.", "repeat_find"},
	{"home", "goto_line_start"}, {"end", "goto_line_end"},
	{"G", "goto_line"},
	{"g g", "goto_file_start"}, {"g e", "goto_last_line"},
	{"g h", "goto_line_start"}, {"g l", "goto_line_end"}, {"g s", "goto_first_nonblank"},
	{"g t", "goto_window_top"}, {"g c", "goto_window_centre"}, {"g b", "goto_window_bottom"},
	{"g n", "next_buffer"}, {"g p", "previous_buffer"}, {"g a", "last_accessed_buffer"}, {"g w", "goto_word"}, {"g x", "goto_other_column"},
	{"g '", "goto_last_position"}, {"g .", "goto_last_change"},
	{"g d", "goto_definition"}, {"g D", "goto_declaration"}, {"g y", "goto_type_definition"}, {"g i", "goto_implementation"}, {"g r", "goto_references"}, {"g R", "goto_related"},
	{"g u", "change_naming"}, {"g q", "reflow"},
	{"g f", "goto_file"}, {"g H", "goto_hint"},
	{"g C", "callers"}, {"g O", "calls"}, {"g S", "supertypes"}, {"g B", "subtypes"},
	{"] d", "goto_next_diagnostic"}, {"[ d", "goto_prev_diagnostic"}, {"] D", "goto_last_diagnostic"}, {"[ D", "goto_first_diagnostic"},
	{"] q", "goto_next_quicklist_entry"}, {"[ q", "goto_prev_quicklist_entry"}, {"] Q", "goto_last_quicklist_entry"}, {"[ Q", "goto_first_quicklist_entry"}, {"space q", "quicklist"}, {"space e", "explorer"}, {"space w", "session_picker"}, {"|", "shell_pipe"}, {"!", "shell_command"},
	{"space d", "diagnostics_picker"}, {"space D", "workspace_diagnostics_picker"},
	{"] g", "goto_next_hunk"}, {"[ g", "goto_prev_hunk"}, {"space g s", "stage_hunk"}, {"space g u", "unstage_hunk"}, {"space g g", "changes_picker"}, {"space g c", "commit"}, {"space g b", "blame_line"}, {"space g d", "diff_view"}, {"space g h", "file_history"}, {"space g r", "reset_hunk"},
	{"] x", "goto_next_conflict"}, {"[ x", "goto_prev_conflict"}, {"space g o", "take_ours"}, {"space g t", "take_theirs"}, {"space g a", "take_both"}, {"space g n", "take_neither"}, {"space g m", "merge_view"}, {"space g p", "diff_put"}, {"space g f", "diff_get"},
	{"space r", "rename_symbol"}, {"space a", "code_action"}, {"space i", "accept_inlay_hints"}, {"space h", "select_uses"}, {"space C", "write_colour"},
	{"space k", "hover"}, {"space s", "symbol_picker"}, {"space S", "workspace_symbol_picker"},
	{"] p", "next_paragraph"}, {"[ p", "previous_paragraph"}, {"] space", "add_blank_line_below"}, {"[ space", "add_blank_line_above"},

	{"C-d", "half_page_down"}, {"C-u", "half_page_up"},
	{"C-f", "page_down"}, {"C-b", "page_up"}, {"pagedown", "page_down"}, {"pageup", "page_up"},
	{"z z", "align_view_centre"}, {"z t", "align_view_top"}, {"z b", "align_view_bottom"},
	{"z j", "scroll_down"}, {"z k", "scroll_up"},
	{"z a", "toggle_fold"}, {"z o", "open_fold"}, {"z c", "close_fold"}, {"z O", "open_folds_inside"}, {"z C", "close_folds_inside"},
	{"z R", "open_all_folds"}, {"z M", "close_all_folds"}, {"z f", "mark_fold"}, {"] z", "goto_next_fold"}, {"[ z", "goto_prev_fold"},

	{"C-w v", "vsplit"}, {"C-w C-v", "vsplit"}, {"C-w s", "hsplit"}, {"C-w C-s", "hsplit"},
	{"C-w q", "close_view"}, {"C-w C-q", "close_view"}, {"C-w o", "close_other_views"}, {"C-w C-o", "close_other_views"},
	{"C-w w", "next_view"}, {"C-w C-w", "next_view"},
	{"C-w h", "view_left"}, {"C-w C-h", "view_left"}, {"C-w left", "view_left"},
	{"C-w l", "view_right"}, {"C-w C-l", "view_right"}, {"C-w right", "view_right"},
	{"C-w k", "view_up"}, {"C-w C-k", "view_up"}, {"C-w up", "view_up"},
	{"C-w j", "view_down"}, {"C-w C-j", "view_down"}, {"C-w down", "view_down"},

	{"v", "select_mode"}, {"esc", "normal_mode"},
	{"x", "extend_line_below"}, {"X", "extend_to_line_bounds"},
	{"%", "select_all"},
	{"s", "select_regex"}, {"S", "split_selection"}, {"A-s", "split_selection_on_newline"}, {"K", "keep_selections"}, {"A-K", "remove_selections"},
	{"C", "copy_selection_on_next_line"}, {"A-C", "copy_selection_on_prev_line"},
	{",", "keep_primary_selection"}, {"A-,", "remove_primary_selection"},
	{";", "collapse_selection"}, {"A-;", "flip_selections"}, {"A-:", "ensure_selections_forward"},
	{"(", "rotate_selections_backward"}, {")", "rotate_selections_forward"},
	{"A-(", "rotate_contents_backward"}, {"A-)", "rotate_contents_forward"},
	{"_", "trim_selections"}, {"&", "align_selections"},
	{"A-o", "expand_selection"}, {"A-up", "expand_selection"}, {"A-i", "shrink_selection"}, {"A-down", "shrink_selection"},
	{"A-n", "select_next_sibling"}, {"A-right", "select_next_sibling"}, {"A-p", "select_prev_sibling"}, {"A-left", "select_prev_sibling"},
	{"m m", "match_brackets"}, {"m a", "select_textobject_around"}, {"m i", "select_textobject_inside"},
	{"m s", "surround_add"}, {"m r", "surround_replace"}, {"m d", "surround_delete"},

	{"i", "insert_mode"}, {"a", "append_mode"},
	{"I", "insert_at_line_start"}, {"A", "insert_at_line_end"},
	{"o", "open_below"}, {"O", "open_above"},
	{"d", "delete_selection"}, {"A-d", "delete_selection_noyank"},
	{"c", "change_selection"}, {"A-c", "change_selection_noyank"},
	{"y", "yank"}, {"p", "paste_after"}, {"P", "paste_before"}, {"R", "replace_with_yanked"},
	{"space y", "yank_to_clipboard"}, {"space p", "paste_clipboard_after"}, {"space P", "paste_clipboard_before"},
	{"space R", "replace_with_clipboard"},
	{"\"", "select_register"},
	{"r", "replace"}, {"~", "switch_case"}, {"`", "switch_to_lowercase"}, {"A-`", "switch_to_uppercase"},
	{">", "indent"}, {"<", "unindent"}, {"=", "format_selections"}, {"J", "join_selections"}, {"A-j", "move_lines_down"}, {"A-k", "move_lines_up"}, {"A-l", "swap_next"}, {"A-h", "swap_previous"}, {"C-a", "increment"}, {"C-x", "decrement"},
	{"C-c", "toggle_comments"}, {"space c", "toggle_comments"},
	{"u", "undo"}, {"U", "redo"}, {"A-u", "earlier"}, {"A-U", "later"},
	{".", "repeat_change"}, {"Q", "record_macro"}, {"q", "replay_macro"},

	{"/", "search"}, {"?", "search_back"}, {"n", "search_next"}, {"N", "search_prev"}, {"*", "search_selection"},
	{"space f", "file_picker"}, {"space F", "file_picker_in_current_directory"}, {"space o", "recent_files"}, {"space b", "buffer_picker"}, {"space u", "undo_picker"}, {"space ?", "command_palette"}, {"space /", "global_search"},
	{"C-o", "jump_backward"}, {"C-i", "jump_forward"}, {"tab", "jump_forward"}, {"C-s", "save_jump"}, {"space j", "jump_picker"},
	{"M", "set_mark"}, {"A-m", "remove_mark"}, {"'", "goto_mark"}, {"space m", "mark_picker"}, {"space '", "last_picker"}, {"space t", "todo_picker"}, {"space \"", "register_picker"},
	{":", "command_mode"}, {"C-z", "suspend"},
}

var insertKeys = [][2]string{
	{"esc", "normal_mode"},
	{"ret", "insert_newline"}, {"C-j", "insert_newline"}, {"tab", "insert_tab"}, {"S-tab", "prev_snippet_stop"}, {"C-x", "completion"},
	{"backspace", "delete_char_backward"}, {"C-h", "delete_char_backward"}, {"S-backspace", "delete_char_backward"},
	{"del", "delete_char_forward"}, {"C-d", "delete_char_forward"},
	{"C-w", "delete_word_backward"}, {"A-backspace", "delete_word_backward"}, {"A-d", "delete_word_forward"},
	{"C-u", "kill_to_line_start"}, {"C-k", "kill_to_line_end"},
	{"C-r", "insert_register"}, {"C-s", "commit_undo_checkpoint"},
	{"left", "move_char_left"}, {"right", "move_char_right"}, {"up", "move_line_up"}, {"down", "move_line_down"},
	{"home", "goto_line_start"}, {"end", "goto_line_end"}, {"pageup", "page_up"}, {"pagedown", "page_down"},
}

func defaultKeymap() map[Mode]*keyNode {
	normal, insert := &keyNode{}, &keyNode{}
	for _, m := range []struct {
		node *keyNode
		keys [][2]string
	}{{normal, normalKeys}, {insert, insertKeys}} {
		for _, k := range objectKinds {
			if m.node == normal {
				m.keys = append(m.keys, [2]string{"] " + string(k.key), "goto_next_" + k.name}, [2]string{"[ " + string(k.key), "goto_prev_" + k.name})
			}
		}
		for _, b := range m.keys {
			if err := m.node.bind(b[0], b[1]); err != nil {
				panic(err) // a mistake in the tables above
			}
		}
	}
	return map[Mode]*keyNode{Normal: normal, Select: normal, Insert: insert}
}
