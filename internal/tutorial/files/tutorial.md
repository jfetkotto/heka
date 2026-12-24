# The heka tutorial

Welcome. This is a file like any other, and you are in the editor already.
You learn heka here by using it: each lesson has a few keys, and something
to try them on.

- This is your own copy. Change what you like, nothing can break.
- Part 1 is enough to edit files. The rest can wait for another day.
- heka opens this where you left off. To keep your changes, write the file
  as lesson 4 says. `heka tutorial restart` in a shell gives you a fresh
  copy.

For now, the arrow keys move. Go down until you see lesson 1.


# Part 1: The basics

## Lesson 1: Getting around, and getting out

In most editors a key types a letter. In heka keys are commands, until you
say that you want to type. Which of the two it is depends on the **mode**,
which the line at the bottom shows on the left. It says NORMAL now: keys
are commands.

Four keys move, and they lie under your right hand:

- `h` left
- `j` down
- `k` up
- `l` right

The arrow keys do the same, but these save you the way there and back.

**If you are ever lost, press `esc`.** It stops whatever you were doing
and takes you back to normal mode. Press it twice if in doubt.

Try it: two characters got in that do not belong. Move to each of them,
and press `d`, which deletes.

Change this:

```
The demo%n is late ag#ain.
```

into this:

```
The demon is late again.
```

To leave heka, type `:q` and press return. Typing `:` opens a line at the
bottom of the screen for commands that have names. If you have changes
that are not written, heka tells you and stays. `:q!` leaves anyway, and
loses them.

Do not leave just yet, or do: `heka tutorial` brings you back.

**Recap:** `h` `j` `k` `l` move, `d` deletes, `esc` gets you out of
trouble, `:q` leaves.


## Lesson 2: Typing text

To type text, go from normal mode to **insert mode**:

- `i` types before the cursor
- `a` types after it

The bottom line says INSERT. Now letters are letters. `esc` takes you back
to normal mode. Do that as soon as you have typed what you wanted: you
spend most of your time in normal mode.

While you type, a list of words can show up. Ignore it for now and type
on.

Try it:

1. Move to the `h` of "Th", press `a`, type `e`, and press `esc`.
2. Move to the `s` of "seventh", press `i`, type "the " with the space,
   and press `esc`.

Change this:

```
Th moon is in seventh house.
```

into this:

```
The moon is in the seventh house.
```

Four more keys start insert mode somewhere else, so that you need not move
there first:

- `I` at the start of the line
- `A` at the end of the line
- `o` on a new line below
- `O` on a new line above

Try it: with `I` on the first line, then `A` and `o` on the second. Press
`esc` after each.

Change this:

```
old ones have awoken
and they
```

into this:

```
The old ones have awoken
and they want
a cup of tea.
```

**Recap:** `i` and `a` type at the cursor, `I` and `A` at the ends of the
line, `o` and `O` on a new one, and `esc` stops.


## Lesson 3: Select, then act

This is the idea that all of heka is built on: **first you select, then
you say what to do with it.** You always see what is going to change
before it does.

Moving by words selects them on the way:

- `w` to the start of the next word
- `e` to the end of this word
- `b` back to the start of the word

Press `w` a few times on this line and watch what is highlighted. Each
time it is the last word you went over, and not all of them.

Then you act on what is selected:

- `d` deletes it
- `c` changes it: deletes it, and goes to insert mode

Try it on the first line of this:

1. Go to the start of the line, and press `w` twice. "the " is selected.
2. Press `d`.
3. Move to the `k` of "knocked" with `l`. Press `e` to select the word,
   then `c`, type "sneezed", and press `esc`.

Change this:

```
The the ghost knocked politely.
```

into this:

```
The ghost sneezed politely.
```

For lines there is `x`. It selects the whole line, and pressed again the
next line too.

Try it: go to "Feed the goldfish.", press `x` twice, and `d`.

Change this:

```
Light the black candles.
Feed the goldfish.
Pay the gas bill.
Summon the demon.
```

into this:

```
Light the black candles.
Summon the demon.
```

**Recap:** `w` `e` `b` select words, `x` lines. `d` deletes what is
selected, and `c` changes it.


## Lesson 4: Undo and saving

- `u` undoes the last change, and the one before it, and so on
- `U` does it again

Try it: press `x` and `d` on this line. It is gone. Press `u`, and it is
back. Press `U` and `u` as often as you like.

So there is nothing to be afraid of. If something happens that you did not
want, press `u`.

Your changes are only on the screen until you write them to the file.
These start with `:` as `:q` did, and return ends them:

- `:w` writes the file
- `:wq` writes it and leaves

Try it: type `:w` and press return. The message at the bottom says what
was written. While a file has changes that are not written, `[+]` is next
to its name, in the line above the messages.

If another program changes a file that you have open, heka reads it again,
and `u` undoes that too. What you have not written yet it leaves alone.

**Recap:** `u` undoes, `U` does it again, `:w` writes.


## Lesson 5: Copy and paste

- `y` copies what is selected. Vim calls this **yanking**, and so does
  heka
- `p` pastes after the selection
- `P` pastes before it

What you delete with `d` is yanked too. So to move something, delete it
and paste it where it should be. Lines go in as whole lines.

Try it: on the line "Regret it.", press `x`, `d`, and then `p`.

Change this:

```
Regret it.
Open the cursed book.
```

into this:

```
Open the cursed book.
Regret it.
```

`R` puts what you yanked in the place of what is selected.

Try it: on "cursed" press `e` and `y`. Then go to "holy", press `e` and
`R`.

Change this:

```
cursed sword
holy socks
```

into this:

```
cursed sword
cursed socks
```

This does not touch the clipboard that your other programs use. For that
press space first:

- `space y` yanks to the clipboard
- `space p` pastes from it

**Recap:** `y` yanks, `p` pastes, `d` and `p` move, `R` replaces. With
space in front `y` and `p` use the clipboard of the system.


## Lesson 6: Getting help

You need not remember all this. Many commands are two keys, and after the
first heka shows what can follow.

Try it: press `g` and wait to see where you can go. `esc` closes it. Do
the same with the space bar, which has the most.

Two more places to look:

- `space ?` lists every command with its keys. Type a part of what you
  look for, such as "upper", and `esc` closes it.
- After `:` a menu shows the commands with names. Type the start of one
  and press tab to complete it.

**Recap:** wait after a key, or press `space ?`.

**You can edit files now.** If that is enough for today, type `:wq`. To
edit a file of yours, type `heka` and its name in a shell.


# Part 2: Faster editing

## Lesson 7: Moving further

- `f` and a character: select up to and with the next one of it
- `t` and a character: the same, but stop before it
- `F` and `T` go back instead

Try it: at the start of the line press `f`, then `>`, then `d`.

Change this:

```
mumble, chant, mumble> Who dares wake me?
```

into this:

```
 Who dares wake me?
```

A number before a command does it that many times: `5j` goes down five
lines.

Try it: on the first line press `3x`, then `d`.

Change this:

```
I am the chosen one.
No, I am the chosen one.
We are both the chosen one.
I only came to fix the boiler.
```

into this:

```
I only came to fix the boiler.
```

The numbers at the left count from the line you are on, so you can read
off how far to go.

To go further:

- `g h` and `g l` go to the start and the end of the line
- `g g` and `g e` go to the first and the last line of the file
- `ctrl-d` and `ctrl-u` go down and up by half a screen
- `g w` shows two letters on each word that you can see: type them to go
  there

Try it: press `g w`, and go to a word on this screen. This is the quickest
way to anywhere you are looking at.

If you went to the end of the file with `g e`, `ctrl-o` brings you back
here. More on that in lesson 16.

**Recap:** `f` and `t` go to a character, `g w` to any word, a number
repeats.


## Lesson 8: Select mode

When you press `w` again, the selection starts anew. To make it grow
instead, press `v` first. The bottom line says SELECT, and now every way
to move makes the selection longer. `v` again or `esc` ends it.

Try it: press `w` twice, so that "old " is selected. Then press `v`, `w`
twice more, and `d`.

Change this:

```
The old damp forgotten crypt hummed.
```

into this:

```
The crypt hummed.
```

Two keys for when the selection is not quite right:

- `;` reduces it to the cursor
- `alt-;` moves the cursor to its other end, to make it longer there

On a Mac, Terminal has to be told that the option key is alt: in its
settings, for a profile, under Keyboard, "Use Option as Meta key".

**Recap:** `v` makes selections grow, `;` drops them.


## Lesson 9: Search

Press `/`, type what you look for, and press return. The place it was
found is selected, so you can act on it at once.

- `n` goes to the next place
- `N` goes back to the one before
- `*` searches for what is selected: press `n` after it
- `esc` takes away the marks on all that was found

Try it: go to the first line below, and search for "teh" with `/`. Press
`c`, type "the", and press `esc`. Then `n` for the next one, and the same
again.

Change this:

```
Now teh stars are right,
teh gate is open, and teh
Elder God has parked badly.
```

into this:

```
Now the stars are right,
the gate is open, and the
Elder God has parked badly.
```

What you type is a **regular expression**: `c.t` finds cat and cut. For a
dot itself type `\.`, and the same for `*`, `+`, `?` and brackets.

**Recap:** `/` searches, `n` and `N` go through what was found.


## Lesson 10: Several cursors

You did the same thing three times just now. heka can have many cursors,
and all of them do what you type.

`C` puts another cursor on the line below.

Try it: at the start of the first line press `C` twice, then `i`, type "-
", and press `esc`. Press `,` to go back to one cursor.

Change this:

```
eye of newt
toe of frog
oat milk
```

into this:

```
- eye of newt
- toe of frog
- oat milk
```

`s` is even better: it selects everything in the selection that matches.

Try it: press `x` to select the line. Press `s`, type "goat", and press
return. Then `c`, type "toad", `esc`, and `,`.

Change this:

```
goat goat vicar goat
```

into this:

```
toad toad vicar toad
```

- `S` is the other way round: it splits the selection at what matches
- `%` selects the whole file, so `%` and `s` change something everywhere
- `K` keeps only the selections with a match in them, and `alt-K` removes
  those: `alt-s` makes one of each line, and `K` leaves the lines you want

Several selections can also swap places, with `alt-)` and `alt-(`.

Try it: press `x`, `s`, type `\w+` for "any word", and press return. Then
`alt-)`, and `,`.

Change this:

```
doom impending
```

into this:

```
impending doom
```

And lines can be sorted: select them, and type `:sort`. Try it with `3x`.

Change this:

```
vampires
banshees
ghouls
```

into this:

```
banshees
ghouls
vampires
```

**Recap:** `C` adds a cursor below, `s` selects what matches, `,` goes
back to one.


## Lesson 11: Inside and around

Often you want what is between brackets or quotes. The keys for that start
with `m`, for "match":

- `m i` and a character select inside: `m i (` what is in the brackets
- `m a` and a character select around: the brackets as well

You can be anywhere inside. It works with `(`, `[`, `{`, `<`, quotes, and
with `w` for a word and `p` for a paragraph.

If it does nothing, more is selected than what is inside, as after `f`.
`;` drops the selection, and then it works.

Try it: go to any letter of "something in Latin" with `l`, press `m i (`,
then `c`, type "pizza", and press `esc`.

Change this:

```
Chant (something in Latin) three times.
```

into this:

```
Chant (pizza) three times.
```

You can change what is around, too:

- `m s` and a character add it around the selection
- `m r` and two characters replace the first with the second
- `m d` and a character remove it

Try it:

1. Go to the `b` of "boo", press `e` to select it, and press `m s "`.
2. Go to any letter of "Kevin", and press `m r " (`.
3. Go to any letter of "ever", and press `m d (`.

Change this:

```
The skull said boo to me.
Its name is "Kevin" now.
Do not (ever) feed it.
```

into this:

```
The skull said "boo" to me.
Its name is (Kevin) now.
Do not ever feed it.
```

`m m` jumps from a bracket to the one that belongs to it.

**Recap:** `m i` inside, `m a` around, `m s` `m r` `m d` add, replace and
remove.


## Lesson 12: Small changes

These need no insert mode:

- `r` and a character replace what is selected with it
- `~` turns small letters into capitals and back
- `J` joins the line with the next one
- `ctrl-a` and `ctrl-x` count the number at the cursor up and down, and on
  a word such as true they put false in its place
- `g u` and a letter write the name at the cursor in another style: `s` for
  snake_case, `c` for camelCase, `p` for PascalCase, `u` for UPPER_CASE
- `>` and `<` move lines to the right and to the left
- `alt-j` and `alt-k` move lines down and up
- `] space` and `[ space` add an empty line below or above, and leave you
  where you are
- `&` puts spaces before the selections for them to line up: select some
  lines, then `s`, `=` and enter to select each =, and `&`

Try it, line by line:

1. On the "o" of "cot" press `r`, then `a`.
2. Press `x`, then `~`.
3. Press `J`.
4. Go to the number and press `ctrl-a`.

Change this:

```
The cot circled the pentagram.
aBRACADABRA
These two spirits
share one sheet.
Room 665
```

into this:

```
The cat circled the pentagram.
Abracadabra
These two spirits share one sheet.
Room 666
```

**Recap:** `r` `~` `J` `ctrl-a` `ctrl-x` `>` `<` `alt-j` `alt-k` `&`.


## Lesson 13: Doing it again

`.` repeats the last change where you are now.

Try it: on the first line press `A`, type "!", and press `esc`. Then `j`
and `.`, and once more `j` and `.`.

Change this:

```
hex
curse
mild inconvenience
```

into this:

```
hex!
curse!
mild inconvenience!
```

For more than one step, record a **macro**:

- `Q` starts to record, and `Q` again stops
- `q` plays it

Make it end where the next one starts, so that you can play it again and
again.

Try it, from the first line. Press these one after the other:

1. `Q` to start, and `g h` to be at the start of the line for sure.
2. `f`, space, and `d`, which deletes "name: ".
3. `A`, type " has risen.", and `esc`.
4. `j` to go to the next line, and `Q` to stop.
5. `q` for the second line, and `q` for the third.

Change this:

```
name: Zorgath
name: Malphas
name: Susan
```

into this:

```
Zorgath has risen.
Malphas has risen.
Susan has risen.
```

What you yank can have a name too. `"` and a letter in front of `y` or `p`
use the **register** of that name: `" a` then `y` yanks to a, and `" a`
then `p` pastes from it, whatever you yanked in between. After `"` you see
what each one has, and `space "` lists them with all of it.

**Recap:** `.` repeats a change, `Q` and `q` a whole series of them.


# Part 3: Working with files

Next to this file there are more to practise with, such as `shopping.txt`
and `shapes.go`. The lists in these lessons show the files of the project that
heka was started in, which lesson 14 explains. If you opened the tutorial
from inside heka, write it with `:w`, leave, and start it with
`heka tutorial`.

## Lesson 14: Finding files and text

- `space f` finds a file: type any letters of its name
- `space o` lists the files you had open lately
- `space b` lists those that are open now, which are called buffers
- `space /` searches the text of all files
- `space t` lists what is left to do: comments with TODO, FIXME or XXX

In these lists the arrow keys choose, return opens, and `esc` closes the
list. `space '` brings the last one back as you left it, for the next thing
that it found.

Try it:

1. Press `space f`, type "shop", and press return. You are in another
   file.
2. Press `space b` and return to come back here.
3. Press `space /`, type "marzipan", and choose the line in the other
   file. Then come back with `space b`.

You can also type the name: `:open` and a file, with tab to complete it.
To have the text of another file in this one, `:read` and its name put it
below the line you are on.

### Shell commands

- `:!` and a command run it, with the whole terminal, as in `:!make`.
  Press return to come back.
- `|` sends what is selected through a command, and puts what it writes in
  its place. Try it on the list in `shopping.txt`: `%`, then `|` and `sort`.
- `:read !date` puts in what a command writes, below the line you are on.

In all of these `%` stands for the file you are in, as in `:!wc -l %`.

### Going through what was found

To visit all that `space /` found, and not only one, press `ctrl-q` in the
list. That keeps it as the **quicklist**, below the text.

1. Press `space /`, type "marzipan", and then press `ctrl-q`.
2. `] q` goes to the next place, and `[ q` to the one before. What was
   found is selected, so that `c` changes it.
3. `space q` hides the list, and shows it again. In the list, return goes
   to a line, and `d` takes one off.

This works in other lists of places too, such as those of errors
(`space d`) and of where a name is used (`g r`).

### Replacing in all files

`:replace marzipan nougat` looks for a word in the whole project, and
lists the lines where it would put another. Nothing is changed yet.
`ctrl-x` leaves a line out, or takes it in again, and `alt-x` does so with
all that are listed, for which you can type a part of a name first.

Return makes the changes. They are not written: look at them, press `u`
in a file to undo those in it, and write them all with `:wa`.

The first word is a regex, in which case matters. `$1` stands for what its
first group has. Put quotes around what has spaces in it.

### What is a project?

`space f` and `space /` look through the **project**. To find it, heka
begins at the directory that you started it in, and goes up until there is
one with `.git` in it. That directory is the top of the project, and
everything below belongs to it. Without any `.git`, the project is the
directory that you started in.

- It does not matter which file you have open. After `cd notes` and
  `heka ../code/main.go`, the project is that of `notes`.
- What git ignores is left out. Without git, hidden files are.
- `space F` lists only what is below the directory that you started in,
  for when the project is large.

So start heka somewhere in what you work on. This tutorial is a project
too, as it has a `.git` of its own.

To go to another project without leaving heka, use `:cd` and the directory,
as in a shell. Your files stay open, and `space f`, `space /` and the
explorer are then about the project there. `:cd -` goes back, `:cd` alone
goes home, and `:pwd` says where you are.

Three settings change this. `:config-open` opens the file that they are in:

- `project-markers` says what the top of a project has in it, if that is
  not `.git`. A project can have many repositories in it: put an empty
  file at the top of it all, such as `.my-project`, and set
  `project-markers` to `[".my-project", ".git"]`. The first one counts for
  more, though a `.git` is nearer.
- `exclude` leaves out what you never want to see, though git has it:
  `["build", "*.log", "ip/*/docs"]`.
- `follow-symlinks = true` goes into linked directories as well.

### The explorer

`space e` shows the files of the project as a tree, at the left, with the
cursor on the file that you are in. From there it hides the tree again. The
keys are below the tree, if the screen is high enough:

- return opens a file, or opens and closes a directory
- `l` opens a directory, and `h` closes it or goes to the one around it
- `ctrl-v` opens a file in a new view beside the others, and `ctrl-s` in one
  below
- `a` makes a new file. With a `/` at the end of the name it is a directory
- `r` renames. Change the directory in the path, and the file moves
- `d` deletes, once you have said yes. This cannot be undone
- `s` stages for git, and `u` unstages
- `.` shows what is left out as well

`s`, `u` and `d` take all rows that are selected, so `x x x s` stages three.
At the right is what git says: `M` for changed, `A` for added, `D` for
deleted, `?` for a file that git does not know. A dot is for a directory
with changes in it. The tree follows what other programs do, so there is
nothing to press for that.

Try it: press `space e`, then `a`, type `mine.txt` and press return. Then
delete it with `d`. The setting `explorer-width` makes the tree wider, and
`explorer-icons` has a symbol for each kind of file, with a Nerd Font.

**Recap:** `space f` files, `space b` buffers, `space /` text, `space '` the
last list again, `space e` the tree. The project is the git repository that you started heka in, unless
the settings say otherwise.


## Lesson 15: Several files at once

To see two files side by side, split the view. These keys start with
`ctrl-w`, for "window":

- `ctrl-w v` splits it side by side
- `ctrl-w s` splits it one above the other
- `ctrl-w` and `h`, `j`, `k` or `l` go to the view in that direction
- `ctrl-w q` closes the view

Try it: press `ctrl-w v`, open `shopping.txt` in the new view with
`space f`, go back and forth with `ctrl-w h` and `ctrl-w l`, and close it
with `ctrl-w q`.

If it is hard to see where one view ends, `[editor.split-lines]` in the
settings has the size and the colour of the lines between them.

Closing a view does not close the file. All open files are in the line at
the top:

- `g n` and `g p` go to the next and the one before
- `:buffer-close` closes a file

### Coming back to all of it

If you start heka without a file, it remembers the files and views that are
open when you leave with `:qa`. Start it like that again in the same
project, and "Last session" in the menu brings them back. (`:q` closes the
views one by one, so that only the last is left to remember.)

To keep several of these, give them names:

- `:session add bug` keeps what is open now as "bug"
- `:session bug` goes back to it, and `heka session bug` does so from the
  shell, in any directory
- `space w` lists them all. In the list, `alt-a` adds one and `ctrl-x`
  removes one

A session with a name is kept up to date: leave, and it has what was open
then.

**Recap:** `ctrl-w` is for views, `g n` and `g p` for files, `space w` for
sessions.


## Lesson 16: Finding your way back

heka remembers where you were before you jumped somewhere:

- `ctrl-o` goes back to there
- `g .` goes to your last change in this file, and again to the one before
- `ctrl-i` goes forward again
- `space j` lists all of these places

Try it: press `g e` to go to the end of this file, and `ctrl-o` to come
back.

For a place that you want to keep, set a **mark**:

- `M` and a letter set one here
- `'` and that letter go to it
- `space m` lists all marks
- `alt-m` removes the one on this line

Try it: press `M a`. An "a" shows at the left of the line. Go somewhere
else, and press `' a`. Marks are still there the next time you start heka.

A mark goes to its file as well, from any other.

**Recap:** `ctrl-o` goes back, `M` and `'` are for places to keep.


## Lesson 17: The undo tree

In most editors, undoing and then typing something new loses what you
undid. Not here: heka keeps everything you ever had, as a tree.

Try it on this line:

```
The robes of our order are red.
```

1. Change "red" to "blue", and undo it with `u`.
2. Change "red" to "green".
3. Press `space u`. Both are there, on branches of their own. The arrow
   keys go through them, and you see what each would change.
4. Choose the one with "blue" and press return.

`alt-u` goes back through time itself, whatever branch that was on. And
`:earlier 5m` gives you the file as it was five minutes ago.

You can undo even after closing a file and opening it again.

**Recap:** nothing is ever lost, and `space u` finds it.


## Lesson 18: Folding

Folding hides lines for a while, to see more of the rest. Open `shapes.go`
for this, with `space f`, and go to a line inside one of its functions:

- `z c` closes the fold that you are in, and `z o` opens it
- `z a` does whichever of the two fits
- `z M` closes all folds in the file, and `z R` opens them
- `] z` and `[ z` go to the next fold and the one before

Try all of them. A closed fold shows its first line, and how many lines
are in it.

The colours at the end of `shapes.go` were closed when you opened the
file. They are between two markers that were typed there by hand: open the
fold to see them. `z f` puts such markers around the lines that are
selected.

Come back here with `space b`.

**Recap:** `z a` opens and closes, `z M` and `z R` do so for all.


# Part 4: Code

## Lesson 19: Selecting code

heka knows the grammar of many languages. So you can select what something
is, and not only how it looks. Open `shapes.go` again, and try these:

- `] f` goes to the next function, and `[ f` to the one before
- `m a f` selects the whole function that you are in, and `m i f` what is
  in it
- `m i a` selects an argument, and `m i t` what is in a type
- `alt-l` swaps the argument, port or list entry you are on with the next
  one, and `alt-h` with the one before
- `alt-o` selects what is around the selection: a name, then the call that
  it is in, then the line, and so on. `alt-i` goes back

There are more. Press `m i`, or `]`, and wait: the menu has those that the
language of the file knows, so it is not the same for each.

Try it: move a function. Go to a line inside "perimeter", press `m a f`,
and then `X`, which makes whole lines of what is selected. Press `d`, go
to the end with `g e`, and press `p`. With `u` twice it is back where it
was.

`space c` turns lines into a comment, and back. Try it on a few lines,
after selecting them with `x`.

In a comment, enter and `o` start the next line with its sign. Enter on a
line with nothing but the sign takes it away. `g q` fits a comment or a
paragraph to 80 columns, and `:reflow 60` to 60.

Come back here with `space b`.

**Recap:** `m a f` selects a function, `alt-o` grows the selection,
`space c` comments.


## Lesson 20: Git

This directory is a git repository, with one commit: everything as it was
when you began. If you do not have git, or never heard of it, go on to
lesson 21.

You have changed a lot since then. Coloured bars at the left show the
lines that differ from the last commit. The bottom line has the branch:
red while there is something to commit, with how many lines were added and
removed.

Changes that are next to each other are called a **hunk**:

- `] g` and `[ g` go to the next hunk and the one before
- `space g s` stages the hunk at the cursor, for the next commit
- `space g u` takes it out again
- `space g r` puts back what was there before. `u` undoes that

Then you commit what you staged:

- `space g g` lists all changes, to look through and to stage
- `space g c` opens a message to write: `:wq` there commits, `:q!` gives
  up

Try it: write the file with `:w`. Go to a hunk with `] g`, and stage it
with `space g s`. Press `space g c`. You are in insert mode already: type
"My first ritual", press `esc`, and type `:wq`.

And to find out what happened:

- `space g b` says who last changed this line, when, and why
- `space g h` shows every commit that changed this file. Return compares
  one with what you have now
- `space g d` compares with the last commit, side by side
- `:diff` and two files compares those. With a branch, a tag or a commit it
  shows what differs from that. `heka diff` does the same from a shell

Everything else that git can do is there with `:git`, such as `:git log`
or `:git switch`. There are short names too: `:gss` is for
`:git status -s`.

### When two people change the same line

If you and someone else have changed the same lines, git cannot know who is
right. It writes both into the file and leaves it to you. That is a
**conflict**. What you have is called **ours**, and what comes in
**theirs**:

- `] x` and `[ x` go to the next conflict and the one before
- `space g o` takes ours
- `space g t` takes theirs
- `space g a` takes both, and `space g n` neither
- `space g m` shows the file between ours and theirs, if the window is wide
  enough. The same key ends that

Try it: open `omens.txt` with `space f`. Morwenna and Susan have both kept
a diary of the same week.

1. Go to Monday with `] x`, and believe Morwenna with `space g o`.
2. Go to Wednesday with `] x`, and believe Susan with `space g t`.
3. Go to Friday with `] x`. The goat can do both: `space g a`.

The bottom line says how many are left, and `u` brings one back. After a
real merge, write the file and stage it with `space g s`, which tells git
that you are done with it. `space g g` lists the files that still have
conflicts first.

**Recap:** `] g` and `space g` are for git, and `] x` is for conflicts.


## Lesson 21: Language servers

This one is only to read: there is nothing to try, and you need none of it
for anything else here. Everything so far works in heka by itself.

A **language server** is a separate program that knows one language well.
You install those that you want. If there is one for the language of a
file, heka finds it, and then also has:

- `g d` to go to where the name at the cursor is defined
- `g r` to list where it is used
- `space k` to show what is known about it
- `space r` to rename it everywhere
- `space a` for what the server can do or repair here
- `] d` to go to the next error

and better suggestions while you type. The hints after `space` and `g` have
these keys only if a server for the file does them, but `space ?` lists
them all. Some also show small notes in the
text, such as the names of arguments. Those are not in the file.

To see which servers you have, run `heka health` in a shell.
`heka health python` says what there is for one language.

### What is a workspace?

What a server works on is its **workspace**: a directory, and the code
below that. It is not always the project of lesson 14. One project can
have several programs in it, each a workspace of its own.

heka finds the workspace from the file that you open, not from where you
started. It goes up from there until it sees a **root file**, such as
`go.mod` for Go, `Cargo.toml` for Rust or `package.json` for JavaScript.
Most servers have several, the most telling first, and `.git` last. If
there is none, the workspace is the directory of the file.

If a server does not find your other files, look there first: a root file
can be missing, or be in the wrong place. `heka health main.go` starts the
server for a file and says which directory it works in. To use other root
files, set `roots` for the server in the file that `:languages-open`
opens. The setting `project-markers` is not for servers.

**Recap:** optional, and `heka health` tells you more. `space f` and
`space /` look through the project, servers know their workspace.


# Part 5: Making it yours

## Lesson 22: Settings

- `:theme` and a space, then tab, goes through the themes and shows each
- `:set-theme` does the same, and keeps the one you choose
- `:theme-colours` lists the colours of the theme, by the names that the
  settings have for them
- `:config-open` opens the file with all settings, each with what it does
- `:config-reload` uses that file as it is now

And in a shell:

- `heka setup` writes the files with the settings, to look through and
  change
- `heka setup update` adds settings that are new since then
- `heka health` says whether something is missing or not right

The numbers at the left say how far away each line is, for `5j` and such.
The setting `line-numbers` has them count from the top, or turns them off. With `rainbow-brackets`
each pair of brackets has the colour of how deep it is. `scrolloff` and
`hscrolloff` are how many lines and columns stay in sight around the cursor.

If a project has an `.editorconfig`, heka indents and writes its files as that
says, whatever your own settings are.

**Recap:** `:set-theme` and `:config-open`.


## Lesson 23: Where to go from here

That is all you need, and more than most people use. Edit something real
now, and come back when you wonder whether there is a quicker way.

    Move       h j k l   w e b   f t   g h   g l   g g   g e   g w
    Select     v   x   %   s   C   ,   ;   m i   m a   alt-o
    Change     d   c   r   ~   J   >   <   i a I A o O
    Yank       y   p   P   R   space y   space p
    Again      u   U   .   Q   q   space u
    Search     /   n   N   *   space /
    Files      space f   space b   space o   space e   :open   :w   :q
    Views      ctrl-w v   ctrl-w s   ctrl-w q   g n   g p
    Places     ctrl-o   ctrl-i   M   '   space m
    Folds      z a   z M   z R
    Code       m a f   ] f   space c
    Git        ] g   ] x   space g
    Help       space ?

There is more that has no lesson here: lists of errors, calls between
functions, snippets, and all that git can do. `space ?` has every command,
so have a look through it when you have a moment.

Have fun.
