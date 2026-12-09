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
- [ ] **Phase 2 — Code units for TypeScript and JavaScript**:
  - A bracket finder: a scan of `{}`, `()` and `[]` that skips strings,
    comments, template literals (and the code in their `${}`), and regular
    expressions. Unbalanced brackets fall back to indentation, as JSON
    does.
  - Units: top-level statements — `function`, `class`, `interface`,
    `type`, `enum`, `namespace`, `const X = …` (components and hooks
    included), `export default …` — with the comments above them; methods
    inside a class. In tests, the innermost `it(…)`/`test(…)` call, else
    `describe(…)`.
  - Shown as Go's are: whole up to a cap (`context.typescript.maxLines`),
    else first and last line plus fixed lines.
  - Names for the context menu and "Ask about": `function Notice`,
    `const useSalary`, `interface SalaryRow`, `type Props`, `class Store`,
    `method save`, `it "explains the restriction"`.
  - CSS uses the same finder: a rule is a unit, named by its selector.
- [ ] **Phase 3 — JSX and HTML elements** (only if phase 2 shows that
  whole components are too much to show):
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
- **Lock files.** Mark `pnpm-lock.yaml`, `package-lock.json`, `yarn.lock`
  and `go.sum` as generated by default, so they fold away?
- **Test units.** Is the innermost `it(…)` the right unit in a test file,
  or the `describe(…)` around it?

## Decided
- TypeScript and TSX first; JavaScript comes with them.
- chroma for colours; Go and JSON keep their own highlighters.
- No navigation outside Go in this work.
- The colour size cap is a setting, `display.colourMaxKB`, default 256.

## Revision history
- v1 (2026-12-09): draft.
- v2 (2026-12-09): phase 1 built: chroma colours, language names in
  `fileTypes`, the size cap as a setting, files coloured in parallel.
