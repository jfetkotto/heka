; From Mitos, under the Mozilla Public License 2.0, without comments.
(list_lit
  .
  (sym_lit) @_keyword
  .
  (sym_lit)
  (_)* @function.inside
  (#match? @_keyword "^(defn|defn-|defmacro|defmethod|defmulti|definline)$")) @function.around
(list_lit
  .
  (sym_lit) @_fn
  (_)* @function.inside
  (#match? @_fn "^fn$")) @function.around
(anon_fn_lit
  (_)* @function.inside) @function.around
(list_lit
  .
  (sym_lit) @_keyword
  .
  (sym_lit)
  (_)* @class.inside
  (#match? @_keyword "^(deftype|defrecord|defprotocol|definterface|defstruct)$")) @class.around
(list_lit
  .
  (sym_lit) @_keyword
  .
  (sym_lit)
  (_)* @test.inside
  (#match? @_keyword "^deftest$")) @test.around
(vec_lit
  (_)* @parameter.inside) @parameter.around
(list_lit
  (_) @entry.inside @entry.around)
(vec_lit
  (_) @entry.inside @entry.around)
(map_lit
  (_) @entry.inside @entry.around)
(set_lit
  (_) @entry.inside @entry.around)
(comment) @comment.inside
(comment)+ @comment.around
(dis_expr) @comment.inside
(list_lit
  .
  (sym_lit) @_comment
  (_)* @comment.inside
  (#match? @_comment "^comment$")) @comment.around
