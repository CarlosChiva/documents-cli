# doc — CLI for Obsidian-style Markdown documentation

`doc` (version `0.1.0`) is a small Go command-line tool for
working with plain Markdown documentation in a repository's
`docs/` directory. It reads only what you need — outlines,
search hits, and single sections — and edits sections and
frontmatter without rewriting the rest of the file.

It does not depend on the Obsidian app, plugins, or
`.obsidian/`: it works on the Markdown files themselves (ATX
headings, `[[links]]`, frontmatter, tags).

## Installation

Requires Go (checked by `install.sh`; installation exits
non-zero if `go` is missing):

```sh
./install.sh
```

This builds the binary and installs it to
`${DOC_INSTALL_DIR:-$HOME/.local/bin}/doc`, and installs the
agent skill (see below) to `$HOME/.agents/skills/doc/`.

To install the skill for Claude instead, pass `--claude`
(exactly one location per install):

```sh
./install.sh --claude
```

The skill destination can also be overridden with
`--skill-dir <dir>` (or the `DOC_SKILL_DIR` environment
variable); `<dir>` is the directory that will hold `SKILL.md`.
Reinstalling overwrites the skill. To install the binary
elsewhere, set `DOC_INSTALL_DIR`:

```sh
DOC_INSTALL_DIR=$HOME/bin ./install.sh
```

`doc --version` prints `doc 0.1.0`.

## Uninstallation

```sh
./uninstall.sh
```

Removes the binary from `${DOC_INSTALL_DIR:-$HOME/.local/bin}/doc`
and the skill from both `$HOME/.agents/skills/doc/` and
`$HOME/.claude/skills/doc/`. It is idempotent (missing files are
not errors) and respects `DOC_INSTALL_DIR` and the
`--skill-dir` / `DOC_SKILL_DIR` override, in which case only that
skill directory is cleaned. User `docs/` content, the repository,
and other skills are never touched.

## Root resolution

Every command resolves the docs root in this order:

1. `--root <dir>` — wins. Accepted before or after the
   subcommand (`doc --root docs outline x` and
   `doc outline x --root docs`); after wins when both are given.
2. The nearest `docs/` directory at or above the current
   directory (including when the current directory itself is
   `docs/`).
3. For creation only (`init`, `new`, `section`, `meta` writes,
   `link add`): the nearest ancestor containing `.git`, else the
   current directory — then `<base>/docs/` is created.

Reads never create anything. Without a `docs/` directory a read
fails with exit `2` and suggests `doc init`. Use
`doc init` to create the root (idempotent, creates no files).

File arguments are paths relative to the root, with `/`
separators; the `.md` extension is optional.

## Commands

| Command | Purpose |
|---------|---------|
| `doc init [--root <dir>]` | Create `<base>/docs/` (idempotent) |
| `doc outline <file> [--format lines\|json]` | List headings: `path:line:level:text` |
| `doc search <query> [flags]` | One-line hits across `.md` files |
| `doc get <file> --heading <selector> [...]` | Print one section (or `--all` for the file) |
| `doc meta <file> [--format lines\|json]` | Print frontmatter |
| `doc links <file> [--direction out\|in\|both] [...]` | Outgoing links / backlinks |
| `doc new <file> [...]` | Create a note (exit `4` if it exists) |
| `doc section <file> --heading <selector> --mode replace\|append\|delete [...]` | Edit a section |
| `doc section add <file> --heading <text> [...]` | Add a heading |
| `doc meta <file> --set key=value [...]` | Edit frontmatter |
| `doc link add <file> --target <note> [...]` | Insert a `[[...]]` link |
| `doc help [<command>]`, `doc --version` | Help / version |

`doc help <command>` (or `<command> -h`) shows the exact flags
for a command.

### Flags

| Flag | Commands | Meaning |
|------|----------|---------|
| `--root <dir>` | all | Docs root (before or after the subcommand) |
| `--format lines\|json` | `outline`, `search`, `meta`, `links` | Output format (default `lines`) |
| `--heading <selector>` | `get`, `search`, `links`, `section`, `link add` | Heading path `A/B/C` (or new heading text for `section add`) |
| `--level N` | `get`, `section`, `section add` | Heading level filter (final heading only) |
| `--occurrence N` | `get`, `section` | 1-based disambiguation of duplicate headings |
| `--case-sensitive` | `get`, `section`, `search` | Case-sensitive heading/query matching |
| `--body-only` | `get` | Omit the heading line |
| `--all` | `get` | Print the whole file |
| `--scope headings\|body\|links\|tags\|frontmatter\|all` | `search` | Where to search (default `all`) |
| `--path <glob>` | `search` | Repeatable file filter; `*` within a segment, `**` any segments |
| `--tag <tag>` | `search` | Only files carrying this tag |
| `--max N` | `search` | Maximum hits (default `20`, `0` = unlimited) |
| `--context N` | `search` | Context lines around `body` hits (default `0`) |
| `--regex` | `search` | Treat the query as a Go regexp |
| `--direction out\|in\|both` | `links` | Outgoing, backlinks, or both (default `out`) |
| `--type link\|embed\|all` | `links` | Link kind filter (default `all`) |
| `--title <text>`, `--tags <tag>[,<tag>...]` | `new` | Frontmatter generation |
| `--frontmatter <yaml>` | `new` | Extra frontmatter content (after `title`/`tags`) |
| `--mode replace\|append\|delete` | `section` | Edit mode |
| `--parent <selector>` | `section add` | Parent heading |
| `--position before\|after\|end` | `section add` | Where to insert relative to the parent |
| `--create-parents` | `section add` | Create missing parent-chain headings |
| `--set key=value`, `--unset key`, `--add-tag <tag>`, `--remove-tag <tag>` | `meta` | Frontmatter edits (repeatable) |
| `--target <note>`, `--alias <text>`, `--embed` | `link add` | Link destination, alias, embed form |
| `--position start\|end` | `link add` | Insert at section start or end (default `end`) |
| `--create-target` | `link add` | Create the destination note if unambiguous |
| `--body <text>`, `--body-file <path>\|-` | `new`, `section` | Body content (inline, file, or stdin) |
| `--dry-run` | all write commands | Print a unified diff instead of writing |

Heading selectors are paths `A/B/C` matched against a heading's
ancestor chain, case-insensitive by default. A section runs from
its heading to the next heading of level ≤ its own (or EOF).

## Reading

Prefer the minimum-token flow: outline, then search headings,
then fetch one section — never dump whole files when a section
will do.

```sh
doc outline guide
doc search Install --scope headings
doc get guide --heading Guide/Install
doc get guide --heading Guide/Install --body-only
```

```sh
doc search "install instructions" --scope body
doc search needle --path 'sub/**' --max 10 --context 1
doc meta guide
doc meta guide --format json
```

`doc links <file>` lists outgoing links as
`source:line:status:kind:raw`; `--direction in` lists
backlinks. Targets resolve root-relative, then relative to the
source file, then by unique basename. `broken` (no candidate)
and `ambiguous` (several candidates) are reported, never
guessed.

## Writing

Always run `--dry-run` first, inspect the unified diff, then
run the real command. Writes touch only the target range,
preserve the rest byte-for-byte, and are atomic and verified.

```sh
doc new notes/guide --title "Guide" --tags docs --body "# Guide" --dry-run
doc new notes/guide --title "Guide" --tags docs --body "# Guide"

doc section guide --heading Guide/Install --mode append --body "verify first" --dry-run
doc section guide --heading Guide/Install --mode append --body "verify first"

doc section add guide --heading Troubleshooting --parent Guide --position end --dry-run
doc section add guide --heading Troubleshooting --parent Guide --position end

doc meta guide --set draft=false --add-tag review --dry-run
doc meta guide --set draft=false --add-tag review

doc link add guide --target other --dry-run
doc link add guide --target other
```

`new` exits `4` if the file exists and appends `.md` when
missing. `section --mode replace` keeps the heading line;
`append` adds a blank separator line when needed. `link add`
warns on stderr when the target does not resolve but still
inserts; `--create-target` creates the destination note only
when it is unambiguous. When nothing would change, `--dry-run`
prints `no changes` and exits `0`.

## Agent skill

`install.sh` also installs `skills/doc/SKILL.md` so AI agents
know how to use `doc` efficiently (minimum-token reads,
`--dry-run`-first writes, exit codes). By default it goes to
`$HOME/.agents/skills/doc/`; with `--claude` it goes to
`$HOME/.claude/skills/doc/` instead. Re-running `install.sh`
overwrites the skill.

## Exit codes

| Code | Meaning |
|------|---------|
| `0` | Success |
| `2` | Usage error, no match, no `docs/`, or missing file |
| `3` | Ambiguous heading selector |
| `4` | Conflict (e.g. `new` on an existing file) or write error |

## Limitations

- Setext headings (`Title` underlined with `===` / `---`) are
  not supported; only ATX headings (`#` … `######`) are.
- No Obsidian dependency: the app, plugins, and `.obsidian/`
  are never read or written; only plain Markdown files are.
- Only `*.md` files (case-insensitive extension) are searched
  or listed; symlinks are not followed and hidden directories
  (`.`-prefixed) are skipped.
- Frontmatter parsing supports scalars (string/bool/number)
  and lists of scalars; nested mappings are not parsed.
- `search --scope all` reports at most one hit per line.
