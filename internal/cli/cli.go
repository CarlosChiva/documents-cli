// Package cli implements the doc command dispatch: global flags
// (--root, --version, help), subcommand dispatch, and the read
// and write commands (init, outline, get, meta, search, links,
// new, section, link).
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"documents-cli/internal/root"
)

// Version is the CLI version printed by --version. It is a var so
// release builds can stamp it with
// -ldflags -X documents-cli/internal/cli.Version=<version>;
// plain `go build` keeps the default below.
var Version = "0.1.0"

// Exit codes.
const (
	exitOK        = 0
	exitUsage     = 2 // usage errors, no match, no docs/
	exitAmbiguous = 3 // multiple matches
	exitWrite     = 4 // conflict / write error
)

// Run runs the CLI with the process working directory.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(stderr, "doc: cannot determine working directory: %v\n", err)
		return exitUsage
	}
	return RunWithCWD(args, cwd, stdin, stdout, stderr)
}

// RunWithCWD runs the CLI as if invoked from cwd. It is split out
// from Run so tests can exercise resolution against t.TempDir()
// without changing the process working directory.
func RunWithCWD(args []string, cwd string, stdin io.Reader, stdout, stderr io.Writer) int {
	var preRoot string
	hasPreRoot := false

	// Flags before the subcommand.
	i := 0
	for ; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--root":
			if i+1 >= len(args) || args[i+1] == "" {
				fmt.Fprintln(stderr, "doc: --root requires a value")
				return exitUsage
			}
			i++
			preRoot, hasPreRoot = args[i], true
		case strings.HasPrefix(arg, "--root="):
			value := strings.TrimPrefix(arg, "--root=")
			if value == "" {
				fmt.Fprintln(stderr, "doc: --root requires a value")
				return exitUsage
			}
			preRoot, hasPreRoot = value, true
		case arg == "--version":
			fmt.Fprintf(stdout, "doc %s\n", Version)
			return exitOK
		case arg == "-h" || arg == "--help" || arg == "help":
			return runHelp(args[i+1:], stdout, stderr)
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "doc: unknown flag %q\n", arg)
			return exitUsage
		default:
			goto dispatch
		}
	}

	// No subcommand.
	printUsage(stderr)
	return exitUsage

dispatch:
	subcommand := args[i]
	rest := args[i+1:]
	switch subcommand {
	case "help":
		return runHelp(rest, stdout, stderr)
	case "init":
		return runInit(rest, preRoot, hasPreRoot, cwd, stdout, stderr)
	case "outline":
		return runOutline(rest, preRoot, hasPreRoot, cwd, stdout, stderr)
	case "get":
		return runGet(rest, preRoot, hasPreRoot, cwd, stdout, stderr)
	case "meta":
		return runMeta(rest, preRoot, hasPreRoot, cwd, stdout, stderr)
	case "search":
		return runSearch(rest, preRoot, hasPreRoot, cwd, stdout, stderr)
	case "links":
		return runLinks(rest, preRoot, hasPreRoot, cwd, stdout, stderr)
	case "new":
		return runNew(rest, preRoot, hasPreRoot, cwd, stdin, stdout, stderr)
	case "section":
		return runSection(rest, preRoot, hasPreRoot, cwd, stdin, stdout, stderr)
	case "link":
		return runLink(rest, preRoot, hasPreRoot, cwd, stdin, stdout, stderr)
	case "check", "update":
		if hasPreRoot {
			fmt.Fprintf(stderr, "doc %s: --root is not supported for %s\n", subcommand, subcommand)
			return exitUsage
		}
		if subcommand == "check" {
			return runCheck(rest, stdout, stderr)
		}
		return runUpdate(rest, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "doc: unknown command %q\n", subcommand)
		printUsage(stderr)
		return exitUsage
	}
}

// resolveReadRoot resolves the root for a read operation, writing
// an exit-2 error (suggesting doc init when no docs/ exists) to
// stderr on failure. It never creates anything. Future read
// subcommands use this helper.
func resolveReadRoot(cwd, explicit string, hasExplicit bool, stderr io.Writer) (string, int) {
	if !hasExplicit {
		explicit = ""
	}
	resolved, err := root.ResolveRead(cwd, explicit)
	if err == nil {
		return resolved, exitOK
	}
	switch {
	case errors.Is(err, root.ErrNoDocs):
		fmt.Fprintf(stderr, "doc: %v; run `doc init` to create one\n", err)
	case errors.Is(err, root.ErrRootNotExist), errors.Is(err, root.ErrRootNotDir):
		fmt.Fprintf(stderr, "doc: %v\n", err)
	default:
		fmt.Fprintf(stderr, "doc: cannot resolve root: %v\n", err)
	}
	return "", exitUsage
}

// parseRootFlags extracts --root (before or after a subcommand)
// from args, reporting whether a value was present. It returns the
// remaining arguments and false when parsing fails (missing or
// empty value). The last --root wins.
func parseRootFlags(args []string) (value string, present bool, rest []string, ok bool) {
	rest = make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--root":
			if i+1 >= len(args) || args[i+1] == "" {
				return "", false, nil, false
			}
			i++
			value, present = args[i], true
		case strings.HasPrefix(arg, "--root="):
			v := strings.TrimPrefix(arg, "--root=")
			if v == "" {
				return "", false, nil, false
			}
			value, present = v, true
		default:
			rest = append(rest, arg)
		}
	}
	return value, present, rest, true
}

func runHelp(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stdout)
		return exitOK
	}
	if len(args) == 1 {
		switch args[0] {
		case "init":
			printInitUsage(stdout)
			return exitOK
		case "outline", "get", "meta":
			printReadUsage(args[0], stdout)
			return exitOK
		case "search":
			printSearchUsage(stdout)
			return exitOK
		case "links":
			printLinksUsage(stdout)
			return exitOK
		case "new":
			printWriteUsage("new", stdout)
			return exitOK
		case "section":
			printWriteUsage("section", stdout)
			return exitOK
		case "link":
			printWriteUsage("link add", stdout)
			return exitOK
		case "check":
			printCheckUsage(stdout)
			return exitOK
		case "update":
			printUpdateUsage(stdout)
			return exitOK
		}
	}
	fmt.Fprintf(stderr, "doc: unknown help topic %q\n", strings.Join(args, " "))
	return exitUsage
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `Usage: doc [--root <dir>] [--version] <command> [flags]

Commands:
  init     Create <base>/docs/ (idempotent)
  outline  List the headings of a file
  get      Print a heading's section or the whole file
  meta     Print a file's frontmatter
  search   Search .md files under the root
  links    List links out of, or in to, a file
  new      Create a new note
  section  Edit or add a heading section
  link     Add a link to a file
  check    Check whether a newer release is available
  update   Download and install the latest release
  help     Show help

Flags:
  --root <dir>   Use <dir> as the docs root (before or after the subcommand)
  --version      Print the version

Exit codes: 0 ok, 2 usage/no match/no docs, 3 ambiguous, 4 conflict/write error
`)
}

func printInitUsage(w io.Writer) {
	fmt.Fprintf(w, `Usage: doc init [--root <dir>]

Create <base>/docs/ if it does not exist. Idempotent and creates
no files. Without --root, an existing docs/ above the current
directory is reused; otherwise the base is the nearest ancestor
with .git, else the current directory.
`)
}
