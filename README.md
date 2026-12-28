# doc — CLI for Obsidian-style Markdown documentation

`doc` (version `0.1.3`) is a small Blood command-line tool for
working with plain Markdown documentation in a repository's
`docs/` directory. It reads only what you need — outlines,
search hits, and single sections — and edits sections and
frontmatter without rewriting the rest of the file.

It does not depend on the Obsidian app, plugins, or
`.obsidian/`: it works on the Markdown files themselves (ATX
headings, `[[links]]`, frontmatter, tags). The install scripts
are Bash and build a single binary with Blood; there are no runtime
dependencies beyond the binary itself.

## What it does

- **Token-efficient reads** — `outline`, `search`, `get`, and
  `meta` return a heading map, one-line hits, or a single
  section instead of whole files.
- **Safe writes** — `new`, `section`, `meta`, and `link add`
  support `--dry-run` (unified diff, no changes), then write
  only the target range atomically, preserving the rest of the
  file byte-for-byte.
- **Links and backlinks** — `links` resolves `[[...]]` targets
  and reports `resolved`, `broken`, or `ambiguous` instead of
  guessing.
- **Agent skill** — `install.sh` also installs
  `skills/doc/SKILL.md` so AI agents use `doc` efficiently
  (see [Agent skill](#agent-skill) and [AGENTS](#agents)).
- **Self-management** — `doc check`, `doc update`, and
  `doc uninstall` manage the `doc` installation itself
  without a checkout (see [Updating](#updating) and
  [Uninstallation](#uninstallation)).

## Contents

- [Quick start](#quick-start)
- [Requirements](#requirements)
- [Installation](#installation)
- [Updating](#updating)
- [Releases](#releases)
- [AGENTS](#agents)
- [Uninstallation](#uninstallation)
- [Root resolution](#root-resolution)
- [Commands](#commands)
- [Reading](#reading)
- [Writing](#writing)
- [Agent skill](#agent-skill)
- [Exit codes](#exit-codes)
- [Limitations](#limitations)
- [Development](#development)

## Quick start

```sh
git clone git@github.com:CarlosChiva/documents-cli.git
cd documents-cli
export PATH="$HOME/.blood/bin:$PATH"   # Blood installer location
./install.sh
export PATH="$HOME/.local/bin:$PATH"
doc --version          # doc 0.1.3
```

Add `$HOME/.blood/bin` to `PATH` first (the Blood installer
only prints this export for you to add manually), then run
`./install.sh`, then add the install directory
(`$HOME/.local/bin` by default) to `PATH`. `install.sh` falls
back to `$HOME/.blood/bin/blood` if `blood` is not on `PATH`,
and warns with the exact `export` line if the install directory
is not on `PATH` yet.

Then, in any project that has (or should have) a `docs/` tree:

```sh
doc init                          # creates docs/ (idempotent)
printf '# Guide\n\n## Install\n\nBody.\n' | doc new guide --title Guide --body-file -
doc outline guide
doc get guide --heading Guide/Install
```

## Requirements

- **Blood** (with Clang 16+) — the official Blood installer
  puts its shim at `$HOME/.blood/bin/blood` and only prints
  `export PATH="$HOME/.blood/bin:$PATH"` for you to add
  manually, so add `$HOME/.blood/bin` to `PATH` first.
  `install.sh` and `update.sh` fall back to
  `$HOME/.blood/bin/blood` if `blood` is not on `PATH`, and
  exit with code `1` only if it is found neither on `PATH` nor
  at `$HOME/.blood/bin`.
- **git** — to clone the repository and to update it with
  `update.sh`; not needed to build or install from a downloaded
  archive.
- **Bash** — `install.sh`, `uninstall.sh`, and `update.sh` are
  Bash scripts (Linux, macOS, or WSL).
- A writable `$HOME` (or set `DOC_INSTALL_DIR` /
  `DOC_SKILL_DIR` to a writable directory).

## Installation

### Download the repository

Clone over SSH (the configured `origin`):

```sh
git clone git@github.com:CarlosChiva/documents-cli.git
cd documents-cli
```

Or over HTTPS (requires GitHub credentials):

```sh
git clone https://github.com/CarlosChiva/documents-cli.git
cd documents-cli
```

Access requires GitHub authentication. If an unauthenticated
request returns `404`, sign in or configure credentials first —
that does not mean the repository is missing.

Alternatively, download the ZIP from GitHub while signed in
(**Code → Download ZIP**), extract it, and `cd` into the
extracted directory. git is not needed from an archive.

### Install

In order: add `$HOME/.blood/bin` to `PATH` first, then run
`./install.sh`, then add the install directory to `PATH`:

```sh
export PATH="$HOME/.blood/bin:$PATH"
./install.sh
```

`install.sh` falls back to `$HOME/.blood/bin/blood` if
`blood` is not on `PATH` (for example, if you have not added
it yet), so the first step is not strictly required — but add
it anyway so `blood` is available in your shell afterwards.

This builds the binary and installs it to
`${DOC_INSTALL_DIR:-$HOME/.local/bin}/doc`, and installs the
agent skill (see below) to `$HOME/.agents/skills/doc/`. It
then verifies the installed binary with
`"$INSTALL_DIR/doc" --version`. If the install directory is
not in your current `PATH`, it also warns and prints the
exact `export` line to run — a script cannot modify your
parent shell's `PATH`.

Make sure the install directory is on your `PATH` (for example,
in `~/.bashrc` or `~/.zshrc`):

```sh
export PATH="$HOME/.local/bin:$PATH"
```

Verify the installation:

```sh
doc --version          # doc 0.1.3
doc help
```

### Install options

To install the skill for Claude instead, pass `--claude`
(exactly one location per install):

```sh
./install.sh --claude
```

| Option / variable | Meaning |
|---|---|
| `--claude` | Install the skill to `$HOME/.claude/skills/doc/` instead of the default agents location. |
| `--skill-dir <dir>` (or `--skill-dir=<dir>`) | Install the skill into `<dir>` (the directory that will hold `SKILL.md`); overrides the default and `DOC_SKILL_DIR`. |
| `DOC_SKILL_DIR` | Same override as `--skill-dir`, via environment variable. |
| `DOC_INSTALL_DIR` | Install the binary to `$DOC_INSTALL_DIR/doc` instead of `$HOME/.local/bin/doc`. |
| `-h`, `--help` | Show `install.sh` help. |

```sh
DOC_INSTALL_DIR=$HOME/bin ./install.sh
./install.sh --skill-dir "$HOME/.config/my-agent/skills/doc"
```

Reinstalling overwrites the skill. `install.sh --help` shows
the exact usage.

### Build manually

If you only want the binary (no skill), build it directly:

```sh
cd blood
blood pkg fetch
blood build -o "$HOME/.local/bin/doc"
```

Run `blood pkg fetch` first, as `install.sh` does, then build
from `blood/`; it produces the same `doc` binary that
`install.sh` installs.

## Updating

On another machine, with no checkout and no cron, check
whether a newer release is available and install it:

```sh
doc check
doc update
```

`doc check` compares the compiled version against the latest
GitHub Release and prints the local version, the remote version
and whether an update is available, the versions are equal, or
the local version is newer. It exits `0` in all three cases.
`doc update` downloads the matching prebuilt binary, verifies
its SHA-256 against `checksums.txt`, and installs it to
`${DOC_INSTALL_DIR:-$HOME/.local/bin}/doc`; if the installed
version is already the latest or newer it prints the status and
exits `0` without downloading. `doc update --check` is an alias
for `doc check`. The repository defaults to
`CarlosChiva/documents-cli`; set `DOC_REPO=owner/name` to use
another one.

### From a Git checkout

From a Git checkout, update the installed `doc` with:

```sh
./update.sh
```

This pulls the checkout with `git pull --ff-only`, then
reinstalls by delegating to `./install.sh` (the same flags are
accepted and forwarded: `--claude`, `--skill-dir <dir>`, and
`--skill-dir=<dir>`), and finally verifies the installed binary
with `doc --version`. `DOC_INSTALL_DIR` and `DOC_SKILL_DIR` are
inherited by `install.sh` as usual.

`update.sh` aborts with exit code `1` before touching the
installed binary when the checkout is not a Git work tree (for
example, a downloaded ZIP), `git` or `blood` is missing, `HEAD` is
detached, tracked files are dirty (untracked files are
ignored), no upstream is configured, the pull fails, or
`install.sh` is missing or not executable. Unknown arguments and
a value-less `--skill-dir` exit with code `2` before pulling.
To update an archive install, clone the repository and run
`./install.sh` from the clone instead.

## Releases

Releases are published from `main` by GitHub Actions. To publish
one, bump `version` in `blood/package.blood` by hand and push to
`main`. The workflow extracts that version, and if the tag
`v<version>` does not exist yet it builds prebuilt binaries with
Blood for Linux and macOS on amd64 and arm64 (plus the helper
scripts `doc-check.sh`, `doc-update.sh`, and `doc-uninstall.sh`
and `checksums.txt`) and creates the GitHub Release
`v<version>`. Pushing without a bump is a no-op: the workflow
sees the existing tag and skips the build and the release.

## AGENTS

Instructions for AI agents installing this repository. This
section is self-contained: follow the steps in order and do
not skip verification. Do not use `sudo` unless the user
explicitly authorizes it.

### 1. Check prerequisites

```sh
command -v git
command -v blood
blood --version   # requires Clang 16+ to build
```

If `git` or `blood` is missing, stop and report which one is
missing. Do not claim the installation succeeded.

### 2. Download the repository

Use SSH first; fall back to HTTPS only with credentials. Never
embed a token in a command, script, or log.

```sh
git clone git@github.com:CarlosChiva/documents-cli.git ~/documents-cli
```

```sh
# Fallback (authenticated HTTPS):
git clone https://github.com/CarlosChiva/documents-cli.git ~/documents-cli
```

If `~/documents-cli` already exists, update it instead of
cloning again:

```sh
cd ~/documents-cli
./update.sh
```

A `404` from an unauthenticated request means authentication
is missing, not that the repository does not exist.

### 3. Install

Run from the checkout root. `install.sh` resolves its own
directory, builds the binary from `blood/`, and installs exactly one skill
location:

```sh
cd ~/documents-cli
./install.sh
```

Variants:

```sh
./install.sh --claude                              # Claude skill location
./install.sh --skill-dir "$HOME/.agents/skills/doc" # custom skill dir
DOC_INSTALL_DIR="$HOME/bin" ./install.sh           # custom binary dir
DOC_SKILL_DIR="$HOME/.agents/skills/doc" ./install.sh
```

Re-running `install.sh` overwrites the skill. Do not edit
`install.sh` to work around a failure — report it instead.

### 4. Verify

```sh
export PATH="$HOME/.local/bin:$PATH"   # or $DOC_INSTALL_DIR
doc --version                          # must print: doc 0.1.3
doc help
```

If `doc` is not found, check `DOC_INSTALL_DIR` / `PATH`
before reinstalling.

### 5. Smoke test

In a throwaway directory, confirm reads and writes work, then
clean up:

```sh
rm -rf /tmp/doc-smoke && mkdir -p /tmp/doc-smoke && cd /tmp/doc-smoke
doc init
printf '# Guide\n\n## Install\n\nBody.\n' | doc new guide --title Guide --body-file -
doc outline guide
doc get guide --heading Guide/Install
cd / && rm -rf /tmp/doc-smoke
```

Expected: `doc init` reports `initialized .../docs`,
`doc outline` lists `Guide` and `Install`, and `doc get`
prints the `Install` section.

### 6. Use the skill

After installing, read the installed skill file
(`$HOME/.agents/skills/doc/SKILL.md`, or the `--claude` /
`--skill-dir` location) and follow it: minimum-token reads
(`outline` → `search --scope headings` → `get --heading`),
`--dry-run` first for every write, and `doc help <command>`
for exact flags. Do not invent flags.

### 7. Uninstall (when done)

```sh
doc uninstall
```

This needs no checkout. From a checkout, `./uninstall.sh`
is the legacy equivalent.

If any step fails, stop and report the exact command and exit
code; do not continue as if the installation had succeeded.

## Uninstallation

On another machine, with no checkout and no cron, remove
the binary and the skill with:

```sh
doc uninstall
```

Removes the binary from `${DOC_INSTALL_DIR:-$HOME/.local/bin}/doc`
and only `SKILL.md` from both `$HOME/.agents/skills/doc/` and
`$HOME/.claude/skills/doc/` (a skill directory is removed only
if it is then empty). It is idempotent (missing files are not
errors, and when nothing is removed it prints `nothing to
remove`), and respects `DOC_INSTALL_DIR` and the `--skill-dir`
/ `DOC_SKILL_DIR` override (the flag wins over the variable), in
which case only that skill directory is cleaned. User `docs/`
content, the repository, and other skills are never touched.

### From a checkout (legacy)

From a checkout, the legacy equivalent is:

```sh
./uninstall.sh
```

It removes the same binary and skill locations as
`doc uninstall`.

## Root resolution

Every docs command resolves the docs root in this order
(`check`, `update` and `uninstall` are machine commands that
take no `--root`):

1. `--root <dir>` — wins. Accepted before or after the
   subcommand (`doc --root docs outline x` and
   `doc outline x --root docs`); after wins when both are given.
2. The nearest `docs/` directory at or below the current
   directory, searched downward in subfolders, nearest first
   (including when the current directory itself is `docs/`).
   Ancestors are never searched.
3. For creation only (`init`, `new`, `section`, `meta` writes,
   `link add`): if no `docs/` is found at or below the current
   directory, create `<cwd>/docs/`. There is no `.git` fallback.

Reads never create anything. Without a `docs/` directory at or
below the current directory a read fails with exit `2` and
suggests `doc init`. Use `doc init` to create the root
(idempotent, creates no files).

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
| `doc check` | Check whether a newer release is available |
| `doc update [--check]` | Download, verify and install the latest release |
| `doc uninstall [--skill-dir <dir>]` | Remove the doc binary and skill (idempotent) |
| `doc help [<command>]`, `doc --version` | Help / version |

`doc help <command>` (or `<command> -h`) shows the exact flags
for a command. `doc check`, `doc update` and `doc uninstall`
are machine commands: they take no `--root` and do not need a
`docs/` directory.

### Flags

| Flag | Commands | Meaning |
|------|----------|---------|
| `--root <dir>` | all except `check`, `update` and `uninstall` | Docs root (before or after the subcommand) |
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
| `--regex` | `search` | Treat the query as a regular expression |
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
| `--check` | `update` | Only report whether an update is available (like `doc check`); downloads nothing |
| `--skill-dir <dir>` (or `--skill-dir=<dir>`) | `uninstall` | Remove the skill from `<dir>` instead of the two default locations; overrides `DOC_SKILL_DIR` |
| `-h`, `--help` | `check`, `update`, `uninstall` | Show the command's usage and exit `0` |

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
`--dry-run`-first writes, exit codes). The skill also covers
updating and uninstalling `doc` itself (`doc check`/`doc update`
and `doc uninstall`). By default it goes to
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

- `doc check` exits `0` even when an update is available (also
  when up to date or the local version is newer); it exits `2`
  on usage, network/HTTP/parse errors, no release, missing
  `curl`, invalid local or remote version, empty API base, or
  invalid `DOC_REPO`.
- `doc update` exits `0` on success or when already up to date,
  `1` only for a missing sibling `doc-check.sh` in `--check`,
  `2` on usage, network/HTTP/parse errors, unsupported OS/arch,
  or a missing asset, helper-script asset, or `checksums.txt`,
  and `4` on download, checksum, install, or
  verification-after-restore failures.
- `doc uninstall` exits `0` on success or when there is nothing
  to remove (idempotent), `2` on usage errors (unknown flag,
  extra argument, missing or empty `--skill-dir`, or `--root`),
  and `4` when the home or install directory cannot be resolved,
  a removal fails, or `doc` or a `SKILL.md` is a directory.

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

## Development

Layout:

- `blood/` — Blood package (`blood/package.blood`); entry
  `doc.main`.
- `scripts/` — delegated `doc-check.sh`, `doc-update.sh`, and
  `doc-uninstall.sh` helpers and `gen-version.sh`.
- `skills/doc/SKILL.md` — the installed agent skill.
- `install.sh`, `uninstall.sh`, `update.sh` — install,
  update (pull and reinstall), and remove the binary and the
  skill.
- `.github/workflows/release.yml` — release workflow.

```sh
cd blood && blood test
cd blood && blood build -o /tmp/doc
```
