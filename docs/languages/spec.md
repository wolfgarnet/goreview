# Languages — Living Spec

## Goal
Review a TypeScript and React frontend as well as Go: coloured code, and
the unit around a change — the component, the hook, the type, the test —
shown whole and named, as a Go declaration is today.

Today only Go and JSON are coloured, and every other file folds by
indentation. In a typical frontend almost every file is `.ts` or `.tsx`;
the rest are a few YAML, CSS, HTML, shell, Markdown and SVG files.

## Non-goals
- Navigation (definitions, references) outside Go. It needs a TypeScript
  language server kept running beside goreview: a project of its own.
- A real TypeScript parser. The Go ones keep their parsers in internal
  packages, and parser bindings need cgo. A bracket scan is enough to
  find units.
- Semantic colours (a type named by a variable coloured as a type). Colours
  come from tokens only.
- New colour kinds or theme changes. Every language maps onto the seven
  kinds themes already colour.

## Assumptions & constraints
- **Colours come from chroma** (`github.com/alecthomas/chroma/v2`), pure
  Go, with lexers for TypeScript (TSX included), JavaScript, HTML, CSS,
  YAML, shell, Markdown, Dockerfile, XML and many more. Go and JSON keep
  their own highlighters: they are faster and already tested.
- **Measured** (chroma v2.27.0): a 100 KB TSX file lexes in 44 ms, a
  680 KB TypeScript strings file in 226 ms, HTML, CSS, YAML and shell
  files in about 1 ms each. No lexer errors on any of them. A file is
  coloured twice (old and new side), at load.
- Folding and naming stay in `scope`; colouring stays in `syntax`. One
  language name links them.

## Phases

- [x] **Phase 1 — Colours for every language**:
  - `syntax` gains a chroma highlighter. `syntax.Language` becomes a name
    (`go`, `json`, `typescript`, `yaml`, …) instead of an enum.
  - Detection: a `fileTypes` pattern → `.go` → chroma's lexer for the file
    name (`.ts`, `.tsx`, `.yml`, `Dockerfile`, …) → JSON by content → none.
    A `.json` file keeps the JSON highlighter, not chroma's.
  - chroma's token types map onto the seven kinds (table below).
  - Files over a size cap stay uncoloured, so one huge generated file
    doesn't hold up loading.
  - `fileTypes` takes a language name as well as `go`, `json`,
    `indentation` and `lines` (see design notes). The file types editor
    gets the names as choices.
  - Built-in file types: `*.jsonc` as `json`.
- [x] **Phase 2 — Code units for TypeScript and JavaScript**:
  - A bracket finder: a scan of `{}`, `()` and `[]` that skips strings,
    comments, template literals (and the code in their `${}`), and regular
    expressions. Unbalanced brackets fall back to indentation, as JSON
    does.
  - Units: top-level statements — `function`, `class`, `interface`,
    `type`, `enum`, `namespace`, `const X = …` (components and hooks
    included), `export default …` — with the comments above them; methods
    inside a class. In tests, the innermost `it(…)`/`test(…)` call, else
    `describe(…)`.
  - Shown as Go's are: whole up to a cap (`context.brackets.maxLines`),
    else first and last line plus fixed lines.
  - Names for the context menu and "Ask about": `function Notice`,
    `const useSalary`, `interface SalaryRow`, `type Props`, `class Store`,
    `method save`, `it "explains the restriction"`.
  - CSS uses the same finder: a rule is a unit, named by its selector.
- [x] **Phase 3 — JSX elements** (HTML files left out, see below):
  - The innermost element around a change, `<Dialog>…</Dialog>`, as a unit
    inside a component's markup, named `<Dialog>`. Self-closing tags and
    fragments count.
  - HTML files get the same units.

## Built (phase 1)
- `syntax.Language` is a string: `go`, `json`, or chroma's lexer name in
  lower case (`typescript`, `yaml`, `bash`, `docker`, `react` for `.jsx`).
  `syntax.Lookup` takes a name, an alias or an extension (`ts`, `yml`,
  `sh`), and refuses anything else, so `pythn` is an error rather than a
  guess; chroma's own lookup guesses widely.
- `syntax.Guess`: `.go` → Go; `.json` and `.jsonc` → JSON; chroma by file
  name; JSON by content; else none. `go.mod`, `go.sum` and `go.work` are
  kept from chroma, which takes `.mod` for another language.
- chroma tokenises with line ends left alone, so offsets match the source;
  a source that isn't valid UTF-8 stays uncoloured, since chroma reads
  runes and offsets would drift.
- **The size cap is a setting**, `display.colourMaxKB` (256; 0 colours
  none). It is checked against the larger side. `review.New` colours with
  the default cap; `scope.Apply` colours again only when the settings
  change the outcome. Changing the setting reloads the review.
- **Files colour several at once** in `review.New`, one worker a CPU.
  Measured on a 559-file, 176k-line TypeScript diff: loading took 12.3 s
  colouring one file at a time, 6.1 s in parallel; a 62-file diff 1.4 s,
  then 0.7 s. The rest of the time was there before colours.
- `fileTypes` takes any language name. `scope.Detect` folds a language
  by Go's or JSON's finder when it is one of them, else by indentation;
  `scope.Language` gives the colours. `indentation` and `lines` keep the
  guessed colours. `.json` and `.jsonc` fold as JSON by extension.
- The file types editor offers go, json, typescript, yaml, indentation and
  lines as buttons. Another language is typed after the pattern,
  `*.tmpl html`, and saved by its full name (`ts` → `typescript`). A row
  with such a language shows it as one more button.

## Built (phase 2)
- `scope/brackets.go`. The scanner keeps a stack of modes: code, template
  literal, JSX tag, JSX children; the code of a `${}` or a JSX `{}` is a
  code frame of its own, ended by its own `}`. A `/` or `<` after an
  operand divides or compares; after an operator or `return`, `typeof` and
  the like it starts a regular expression or an element. `<T,>` and
  `<T extends U>` are type parameters. Strings and regular expressions
  left open end at their line, so a stray quote spoils one line.
- The kinds come from the language and the name, never from settings:
  `script` (TypeScript), `script-jsx` (`.tsx`, and JavaScript in any file),
  `css` (no line comments: `//` is part of a URL) and `scss` (SCSS, Less).
- **Units are statements at every level**, not only declarations. A line
  starts a statement when it starts directly in its bracket, in plain
  code, at the least indentation of that bracket's lines; deeper lines
  continue it, closing lines belong to what they close, and comments and
  decorators just above belong to what follows. Blank lines and comments
  at its own level after a statement belong to neither, so a section
  heading doesn't trail the statement before it. In CSS, a line after one
  ending in a comma continues a selector list.
- **What is shown**, as for JSON: the innermost statement around the
  change, widened while the wider one fits `context.brackets.maxLines`
  (150); the first line of every statement around it stays, so a handler
  shows under its component's line. One over the cap shows its first line
  and fixed lines. This settled the test question: a short `describe`
  shows whole, a long one its `it` under the `describe` line.
- **Names** (the context menu, "Ask about"): the innermost statement that
  is a function, class, interface, type, enum, namespace, test
  (`it "…"`, its name whole), class method or arrow property; a `const`
  at the top level, or inside a function only when its value is a
  function (a handler, a hook), not every local; `export default`. Else
  the top-level statement, by its first line. CSS rules are named by
  their selectors, over lines.
- Brackets that don't balance fall back to indentation, as JSON does.
- Measured on a frontend's 1,611 TypeScript and CSS files: every one
  balances; scanning and finding 130k statements takes 0.36 s in all.
  On a 562-file diff, bracket units show 70.7k lines against 57.3k by
  indentation (whole units), a 60-file diff 11.2k against 10.5k.
- **chroma's file-name matching was most of the load time**: it tries
  every lexer's patterns, a few milliseconds a name, and a file is asked
  about several times. Cached by name, a 562-file load went from 6.1 s to
  2.1 s, a 60-file one from 0.7 s to 0.27 s.
- Units inside a JSX `{}` or a template's `${}` (an inline handler in
  markup) are not found: lines there don't start in plain code. The
  statement around them is the unit.

## Built (phase 3)
- The scanner notes each JSX element's lines, tag and the element around
  it. Elements that run over lines are units under the element around
  them, or under the statement that holds them; a change deep in a long
  `return (…)` shows its element, widened while it fits, under the lines
  of what holds it. Of two units the same size, the later wins: an
  element over the statement that starts on its line.
- Only components are named for the context menu, `<Dialog>`, `<Form.Field>`:
  a capital or a dot. A `div` is part of what holds it, so a line in one
  asks about the component or the function around it.
- Measured on the same diffs: 75.3k lines shown against 70.7k after phase
  2 on the 562-file diff, 11.3k against 11.2k on the 60-file one. A change
  deep in markup too long to show used to get the return's first line and
  fixed lines; it now gets its element whole.
- **HTML files left out.** They need a scanner of their own: void
  elements (`<br>`, `<img>`), closing tags that may be left out (`<p>`,
  `<li>`), raw text in `<script>` and `<style>`, comments. A frontend has
  one or two; they keep folding by indentation.

## Design notes
- **Token kinds:**

  | chroma | kind |
  |---|---|
  | Keyword (all) | Keyword |
  | KeywordType, NameBuiltin, KeywordConstant (`true`, `null`, `undefined`) | Builtin |
  | NameFunction, NameTag (JSX and HTML tags), NameAttribute | Function |
  | LiteralString (all), template literal text | String |
  | LiteralNumber (all) | Number |
  | Comment (all) | Comment |
  | everything else | Plain |

  The `${` and `}` of a template literal colour as String, the code inside
  as code. chroma colours a generic's `T` as a tag: accepted.
- **`fileTypes` values.** Today they name how a file folds: `go`, `json`,
  `indentation`, `lines`. With many languages, a value names a language,
  and the language brings its folding:

  | value | colours | folding |
  |---|---|---|
  | `go` | Go | Go declarations |
  | `json` | JSON | JSON containers |
  | `typescript`, `javascript`, `css` | chroma | brackets (phase 2; indentation until then) |
  | another chroma name or alias (`yaml`, `bash`, `python`, …) | chroma | indentation |
  | `indentation` | guessed | indentation |
  | `lines` | guessed | none |

  Existing settings keep their meaning. An unknown name is refused as
  today, listing a few names and saying any chroma name works.
- **Where the size cap sits.** Above it, a file gets no colours; folding
  still works (the bracket scan is linear and cheap).
- **The bracket scan's hard parts:** `/` as division or a regex start
  (after an operand it is division), `<` as JSX or a generic (only `.tsx`
  and `.jsx` have JSX; a `<` there after `(`, `=`, `return`, `,` or `?`
  starts an element), and template literals nested in `${}`.

## Open questions
- None.

## Decided
- TypeScript and TSX first; JavaScript comes with them.
- chroma for colours; Go and JSON keep their own highlighters.
- No navigation outside Go in this work.
- The colour size cap is a setting, `display.colourMaxKB`, default 256.
- The cap for bracket units is `context.brackets.maxLines` (150), shared
  by TypeScript, JavaScript and CSS, rather than a TypeScript key.
- **Lock files are generated** by default, named by their tool
  ("generated by pnpm"): `pnpm-lock.yaml`, `package-lock.json`,
  `yarn.lock`, `go.sum`, `Cargo.lock` and the other package managers'.
  A built-in list rather than defaults in `generated`, which a reviewer's
  own list would replace; `-linguist-generated` in `.gitattributes`
  unmarks one.
- Tests need no rule of their own: widening shows a short `describe` whole
  and a long one's `it` under its line.

## Revision history
- v1 (2026-12-09): draft.
- v2 (2026-12-09): phase 1 built: chroma colours, language names in
  `fileTypes`, the size cap as a setting, files coloured in parallel.
- v3 (2026-12-09): phase 2 built: bracket units for TypeScript,
  JavaScript and CSS, statements at every level, names; chroma's
  file-name matches cached.
- v4 (2026-12-09): phase 3 built: JSX elements as units, components named;
  HTML files left out.
