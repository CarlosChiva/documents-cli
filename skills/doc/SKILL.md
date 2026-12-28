---
name: doc
description: Read and write documentation in a repository's docs/ directory with the doc CLI. Use doc to find headings, read only the needed section, search, list links/backlinks, create notes, and insert or update sections and frontmatter without dumping whole files.
---

# doc — documentation CLI

`doc` (version `0.1.3`) operates on plain Markdown files. It does
not use the Obsidian app, plugins, or `.obsidian/`. Prefer `doc`
over reading whole files: it returns only outlines, hits, and
single sections, which saves tokens and avoids clobbering
unrelated content.

## Root resolution

Every docs command resolves the docs root in this order
(`check`, `update` and `uninstall` are machine commands that
take no `--root`):

1. `--root <dir>` — wins. Accepted before or after the subcommand
   (`doc --root docs outline x` and `doc outline x --root docs`
   both work; after wins when both are given).
2. The nearest `docs/` directory at or below the current
   directory, searched downward in subfolders, nearest first
   (including when the current directory itself is `docs/`).
   Ancestors are never searched.
3. For creation only (`init`, `new`, `section`, `meta` writes,
   `link add`): if no `docs/` is found at or below the current
   directory, create `<cwd>/docs/`. There is no `.git` fallback.

Reads never create anything. Without a `docs/` directory at or
below the current directory a read fails with exit `2` and
suggests `doc init`. File arguments are
paths relative to the root, and the `.md` extension is optional
(`doc outline guide` and `doc outline guide.md` are equivalent).
Run `doc init` to create the root.

## Reading: minimum tokens

Follow this flow. Never use `get --all` and never dump whole
files when a section will do.

```sh
doc outline <file>                                # heading map only
doc search <query> --scope headings               # where does it live?
doc get <file> --heading <A/B/C>                  # just that section
doc get <file> --heading <A/B/C> --body-only      # without the heading line
```

- `doc outline <file> [--format lines|json]` prints
  `path:line:level:text` lines (JSON: an array of
  `{file, line, level, text}`).
- `doc search <query> [...]` returns one line per hit,
  `path:line:scope:excerpt` (JSON: `{file, line, scope,
  excerpt}`). Multiple query words are joined with a space.
  Zero hits print nothing and exit `0`.
  - `--scope headings|body|links|tags|frontmatter|all`
    (default `all`). Prefer `headings` for navigation.
  - `--path <glob>` (repeatable) filters files by root-relative
    path; `*` matches within a segment, `**` matches any number
    of segments (e.g. `--path 'sub/**'`).
  - `--tag <tag>` keeps only files carrying that tag.
  - `--heading <selector>` restricts `body` hits to that
    section; files without the heading are skipped silently.
  - `--max N` (default `20`; `0` = unlimited), `--context N`
    (default `0`; context lines only around `body` hits),
    `--case-sensitive`, `--regex` (regular expression; otherwise
    the query is a literal substring).
- `doc get <file> --heading <selector>` prints only the heading
  line plus its section body, exactly as stored. Add
  `--level N`, `--occurrence N` (1-based) and `--case-sensitive`
  to disambiguate. Without `--heading` and without `--all`,
  `get` is a usage error (exit `2`). Avoid `--all` in normal
  work; it prints the whole file.
- `doc meta <file> [--format lines|json]` prints the frontmatter
  as stored, or as parsed JSON (scalars and lists of scalars)
  with `--format json`. A file without frontmatter exits `2`.

Heading selectors are paths `A/B/C` matched against the
ancestor chain of a heading, case-insensitive by default.
`--level` filters only the final heading. Multiple matches
without `--occurrence` are ambiguous (exit `3`, listing the
occurrences); no match is exit `2`.

## Links and backlinks

```sh
doc links <file>                                # outgoing links
doc links <file> --direction in                 # backlinks
doc links <file> --direction both               # both
doc links <file> --type link|embed|all          # default all
doc links <file> --heading <selector>           # out links in a section
doc links <file> --format json
```

Lines print `source:line:status:kind:raw`. Targets resolve
root-relative first, then relative to the source file, then by
unique basename. `status` is `resolved`, `broken` (no
candidate), or `ambiguous` (several basename candidates) — the
CLI never guesses; report broken/ambiguous links instead of
"fixing" them blindly.

## Writing

Always run `--dry-run` first and inspect the unified diff
(3 lines of context, `--- a/<path>` / `+++ b/<path>`). Only run
the real command after the diff is what you intended. When
nothing would change, `--dry-run` prints `no changes` and exits
`0`. Writes are atomic and verified; the rest of the file is
left byte-for-byte intact (including CRLF endings).

```sh
doc new <file> --title "..." --tags a,b --body "..." --dry-run
doc new <file> --title "..." --tags a,b --body "..."
doc new <file> --body-file body.md     # or --body-file - for stdin
```

`new` fails with exit `4` if the file already exists, appends
`.md` when missing, and generates frontmatter in the order
`title`, `tags`, then any `--frontmatter` content.

```sh
doc section <file> --heading <selector> --mode replace --body "..." --dry-run
doc section <file> --heading <selector> --mode append  --body "..." --dry-run
doc section <file> --heading <selector> --mode delete --dry-run
doc section add <file> --heading <text> --parent <selector> \
  --position before|after|end --dry-run
```

- `replace` keeps the heading line and replaces its body.
- `append` adds the body at the end of the section, with a
  blank separator line when needed.
- `add` creates a new heading. `--level` defaults to
  parent + 1 (or `2` without a parent). `--position after`
  inserts right after the parent heading, `before` before it,
  `end` (default) at the end of the parent's section (or EOF
  without a parent). `--create-parents` creates missing
  segments of the parent chain.
- Bodies come from `--body-file <path>`, `--body-file -`
  (stdin), or short inline `--body`.

```sh
doc meta <file> --set title="New" --add-tag draft --dry-run
doc meta <file> --set title="New" --add-tag draft
doc meta <file> --unset draft --remove-tag draft
```

`meta` writes preserve the rest of the frontmatter and create
it when absent. `--set` takes `key=value` (bool/number/string
values are typed); `--add-tag` / `--remove-tag` edit the `tags`
list.

```sh
doc link add <file> --target <note> --alias "..." --dry-run
doc link add <file> --target <note> --alias "..."
doc link add <file> --target <note> --embed --heading <selector> --position start|end
doc link add <file> --target <note> --create-target
```

Inserts `[[target]]` (or `![[target]]` with `--embed`), with an
alias when given, inside a `--heading` section or at the end of
the file. An unresolved target warns on stderr but is still
inserted; `--create-target` creates the destination note only
when it is unambiguous.

## Updating `doc` itself

To update `doc` itself, check first, then update:

```sh
doc check
doc update
```

`doc check` compares the compiled version against the latest
GitHub Release and prints the local and remote versions and
whether an update is available, the versions are equal, or the
local version is newer (exit `0` in all three cases).
`doc update` downloads the matching prebuilt binary, verifies
its SHA-256 against `checksums.txt`, and installs it to
`${DOC_INSTALL_DIR:-$HOME/.local/bin}/doc`; `doc update --check`
only reports, like `doc check`. These are machine commands:
they take no `--root` and do not need a `docs/` directory.

## Uninstalling `doc`

To remove `doc` itself, no checkout needed:

```sh
doc uninstall
```

It removes only the binary from
`${DOC_INSTALL_DIR:-$HOME/.local/bin}/doc` and only `SKILL.md`
from both `$HOME/.agents/skills/doc/` and
`$HOME/.claude/skills/doc/` (a skill directory is removed only
if it is then empty). `--skill-dir <dir>` (or `DOC_SKILL_DIR`;
the flag wins) removes the skill from that one location
instead. It is idempotent: exit `0` on success or when there
is nothing to remove, `2` on usage errors, and `4` when the
home or install directory cannot be resolved or a removal
fails. Like `check` and `update`, it is a machine command:
no `--root`, no `docs/` needed, and user `docs/`, the
repository, and other skills are never touched.

## Exit codes

| Code | Meaning |
|------|---------|
| `0`  | Success |
| `2`  | Usage error, no match, no `docs/`, or missing file |
| `3`  | Ambiguous heading selector |
| `4`  | Conflict (e.g. `new` on an existing file) or write error |

Run `doc help <command>` (or `<command> -h`) for the exact flags
of a command; do not invent flags.
