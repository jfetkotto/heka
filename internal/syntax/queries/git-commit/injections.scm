; From Mitos, under the Mozilla Public License 2.0, without comments.
((diff) @injection.content
  (#set! injection.language "diff"))
((rebase_command) @injection.content
  (#set! injection.include-children)
  (#set! injection.language "git-rebase"))
