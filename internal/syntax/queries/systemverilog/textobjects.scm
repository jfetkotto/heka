; Functions and tasks
(function_declaration
 (function_body_declaration ";" @function.open "endfunction" @function.close)) @function.around
(task_declaration
 (task_body_declaration ";" @function.open "endtask" @function.close)) @function.around
(class_constructor_declaration ";" @function.open "endfunction" @function.close) @function.around

; What holds the rest: modules, interfaces, programs, packages, classes, ...
(module_declaration
 [(module_ansi_header) (module_nonansi_header)] @class.open "endmodule" @class.close) @class.around
(interface_declaration
 [(interface_ansi_header) (interface_nonansi_header)] @class.open "endinterface" @class.close) @class.around
(program_declaration
 [(program_ansi_header) (program_nonansi_header)] @class.open "endprogram" @class.close) @class.around
(package_declaration ";" @class.open "endpackage" @class.close) @class.around
(class_declaration ";" @class.open "endclass" @class.close) @class.around

; Blocks of statements
(always_construct (statement) @block.inside) @block.around
(initial_construct (statement_or_null) @block.inside) @block.around
(seq_block "begin" @block.open "end" @block.close) @block.around
(seq_block "begin" (simple_identifier) @block.open "end" @block.close) @block.around
(generate_block "begin" @block.open "end" @block.close) @block.around
(generate_block "begin" name: (simple_identifier) @block.open "end" @block.close) @block.around

; Instances, and what they connect
(module_instantiation
 (hierarchical_instance "(" @instance.open ")" @instance.close)) @instance.around

(ansi_port_declaration) @parameter.around
(parameter_port_declaration) @parameter.around
(tf_port_item) @parameter.around
(named_port_connection) @parameter.around
(ordered_port_connection) @parameter.around
(named_parameter_assignment) @parameter.around
(ordered_parameter_assignment) @parameter.around
(list_of_arguments (expression) @parameter.around)

(case_item) @entry.around
(enum_name_declaration) @entry.around
(struct_union_member) @entry.around

[(one_line_comment) (block_comment)] @comment.around
