(function_declaration
  body: (block "{" @function.open "}" @function.close)) @function.around
(method_declaration
  body: (block "{" @function.open "}" @function.close)) @function.around
(func_literal
  body: (block "{" @function.open "}" @function.close)) @function.around

(type_declaration
  (type_spec
    (struct_type (field_declaration_list "{" @class.open "}" @class.close)))) @class.around
(type_declaration
  (type_spec
    (interface_type "{" @class.open "}" @class.close))) @class.around

(parameter_list (_) @parameter.around)
(type_parameter_list (_) @parameter.around)
(argument_list (_) @parameter.around)

((_) @entry.around (#has-parent? @entry.around literal_value))
(field_declaration) @entry.around
(expression_case) @entry.around
(type_case) @entry.around
(communication_case) @entry.around

(block "{" @block.open "}" @block.close) @block.around

(comment) @comment.around

((function_declaration
   name: (identifier) @_name
   body: (block "{" @test.open "}" @test.close)) @test.around
 (#match? @_name "^(Test|Benchmark|Fuzz|Example)"))
