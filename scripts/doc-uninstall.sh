#!/bin/sh
# doc uninstall: remove the doc binary and the doc skill.
#
# Usage: doc uninstall [--skill-dir <dir>]
#
# Removes only <install-dir>/doc and only SKILL.md from each
# skill location (the --skill-dir flag, DOC_SKILL_DIR, or
# both default locations under $HOME), then each skill
# directory only if it is then empty. Idempotent: missing
# files are not errors. User docs/, the repository, and
# other skills are never touched.
#
# Exit 0 on success or when there is nothing to remove;
# exit 2 on usage errors; exit 4 when the home or install
# directory cannot be resolved, a removal fails, or doc or
# a SKILL.md is a directory.
#
# Environment: DOC_INSTALL_DIR, DOC_SKILL_DIR, HOME.

usage() {
    cat <<'EOF'
Usage: doc uninstall [--skill-dir <dir>]

Remove the doc binary from DOC_INSTALL_DIR/doc
(default $HOME/.local/bin) and the doc agent skill from
$HOME/.agents/skills/doc/ and $HOME/.claude/skills/doc/.
Only SKILL.md is removed from each skill location, and a
skill directory is removed only if it is then empty. User
docs/, the repository, and other skills are never touched.
Idempotent: missing files are not errors.

  --skill-dir <dir>   Remove the skill from <dir> instead of
                      the two default locations; overrides
                      DOC_SKILL_DIR.
  -h, --help          Show this help.

Environment: DOC_INSTALL_DIR, DOC_SKILL_DIR, HOME.

Exit 0 on success or when there is nothing to remove; exit 2
on usage errors (unknown flag, extra argument, missing or
empty --skill-dir value, or --root); exit 4 when the home
or install directory cannot be resolved, a removal fails,
or doc or a SKILL.md is a directory.
EOF
}

SKILL_DIR=""
while [ $# -gt 0 ]; do
    case "$1" in
        -h|--help)
            usage
            exit 0
            ;;
        --skill-dir)
            if [ $# -lt 2 ] || [ -z "$2" ]; then
                echo "doc uninstall: --skill-dir requires a value" >&2
                exit 2
            fi
            SKILL_DIR="$2"
            shift 2
            ;;
        --skill-dir=*)
            SKILL_DIR="${1#--skill-dir=}"
            if [ -z "$SKILL_DIR" ]; then
                echo "doc uninstall: --skill-dir requires a value" >&2
                exit 2
            fi
            shift
            ;;
        -*)
            echo "doc uninstall: unknown flag $1" >&2
            exit 2
            ;;
        *)
            echo "doc uninstall: unexpected argument $1" >&2
            exit 2
            ;;
    esac
done

# Resolve the skill directory or directories. A single
# directory (--skill-dir flag, or DOC_SKILL_DIR) is kept in
# SINGLE_DIR; the two default locations are kept separately
# in DEFAULT_AGENTS and DEFAULT_CLAUDE, so paths containing
# spaces or glob characters are never word-split.
SINGLE_DIR=""
DEFAULT_AGENTS=""
DEFAULT_CLAUDE=""
if [ -n "$SKILL_DIR" ]; then
    SINGLE_DIR="$SKILL_DIR"
elif [ -n "${DOC_SKILL_DIR:-}" ]; then
    SINGLE_DIR="$DOC_SKILL_DIR"
elif [ -n "${HOME:-}" ]; then
    DEFAULT_AGENTS="$HOME/.agents/skills/doc"
    DEFAULT_CLAUDE="$HOME/.claude/skills/doc"
else
    echo "doc uninstall: cannot determine skill directories" >&2
    exit 4
fi

if [ -n "${DOC_INSTALL_DIR:-}" ]; then
    INSTALL_DIR="$DOC_INSTALL_DIR"
elif [ -n "${HOME:-}" ]; then
    INSTALL_DIR="$HOME/.local/bin"
else
    echo "doc uninstall: cannot determine install directory" >&2
    exit 4
fi

BIN_PATH="$INSTALL_DIR/doc"

# Inspect every target before removing anything, so a
# directory at a doc or SKILL.md path aborts without
# touching the rest.
if [ -d "$BIN_PATH" ] && [ ! -L "$BIN_PATH" ]; then
    echo "doc uninstall: $BIN_PATH is a directory; refusing to remove it" >&2
    exit 4
fi

# Inspect a skill directory before removing anything, so a
# directory at a SKILL.md path aborts without touching the
# rest. Returns 1 (and prints the reason) when it is one.
check_skill_dir() {
    if [ -d "$1/SKILL.md" ] && [ ! -L "$1/SKILL.md" ]; then
        echo "doc uninstall: $1/SKILL.md is a directory; refusing to remove it" >&2
        return 1
    fi
    return 0
}

if [ -n "$SINGLE_DIR" ]; then
    check_skill_dir "$SINGLE_DIR" || exit 4
else
    check_skill_dir "$DEFAULT_AGENTS" || exit 4
    check_skill_dir "$DEFAULT_CLAUDE" || exit 4
fi

REMOVED=0
if [ -e "$BIN_PATH" ] || [ -L "$BIN_PATH" ]; then
    if ! rm -f "$BIN_PATH"; then
        echo "doc uninstall: cannot remove $BIN_PATH" >&2
        exit 4
    fi
    echo "Removed $BIN_PATH"
    REMOVED=1
fi

# Remove a skill's SKILL.md (only if present), then drop the
# skill directory only if it is now empty.
remove_skill() {
    if [ -e "$1/SKILL.md" ] || [ -L "$1/SKILL.md" ]; then
        if ! rm -f "$1/SKILL.md"; then
            echo "doc uninstall: cannot remove $1/SKILL.md" >&2
            exit 4
        fi
        echo "Removed doc skill from $1"
        REMOVED=1
    fi
    rmdir "$1" 2>/dev/null || true
}

if [ -n "$SINGLE_DIR" ]; then
    remove_skill "$SINGLE_DIR"
else
    remove_skill "$DEFAULT_AGENTS"
    remove_skill "$DEFAULT_CLAUDE"
fi

if [ "$REMOVED" -eq 0 ]; then
    echo "nothing to remove"
fi
exit 0
