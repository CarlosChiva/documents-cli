package cli

import (
	"fmt"
	"io"
	"os"

	"documents-cli/internal/root"
)

// runInit implements `doc init`: create the resolved root directory
// (idempotently) and create no files. A --root after the subcommand
// wins over one before it.
func runInit(args []string, preRoot string, hasPreRoot bool, cwd string, stdout, stderr io.Writer) int {
	// Peel off --root occurrences after the subcommand; any other
	// argument is then inspected for help / unknown flags / extras.
	afterRoot, hasAfterRoot, rest, ok := parseRootFlags(args)
	if !ok {
		fmt.Fprintln(stderr, "doc init: --root requires a value")
		return exitUsage
	}
	for _, arg := range rest {
		if arg == "-h" || arg == "--help" {
			printInitUsage(stdout)
			return exitOK
		}
	}
	if len(rest) > 0 {
		fmt.Fprintf(stderr, "doc init: unexpected argument %q\n", rest[0])
		return exitUsage
	}

	// After wins over before.
	effectiveRoot, hasEffective := preRoot, hasPreRoot
	if hasAfterRoot {
		effectiveRoot, hasEffective = afterRoot, true
	}
	if !hasEffective {
		effectiveRoot = ""
	}

	resolved, err := root.ResolveCreate(cwd, effectiveRoot)
	if err != nil {
		fmt.Fprintf(stderr, "doc init: cannot resolve root: %v\n", err)
		return exitUsage
	}
	if err := os.MkdirAll(resolved, 0o755); err != nil {
		fmt.Fprintf(stderr, "doc init: cannot create %s: %v\n", resolved, err)
		return exitWrite
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		fmt.Fprintf(stderr, "doc init: %s is not a directory\n", resolved)
		return exitWrite
	}
	fmt.Fprintf(stdout, "initialized %s\n", resolved)
	return exitOK
}
