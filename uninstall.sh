#!/usr/bin/env bash
# Uninstall the doc CLI and the doc agent skill.
#
# Usage:
#   ./uninstall.sh [--skill-dir <dir>]
#
# Removes the binary from ${DOC_INSTALL_DIR:-$HOME/.local/bin}/doc
# and the doc skill from both possible locations,
# $HOME/.agents/skills/doc/ and $HOME/.claude/skills/doc/.
# With --skill-dir (or the DOC_SKILL_DIR environment variable),
# the skill is removed from that directory instead of the two
# default locations. Idempotent: missing files and directories
# are not errors. User docs/, the repository, and other skills
# are never touched.
set -euo pipefail

INSTALL_DIR="${DOC_INSTALL_DIR:-$HOME/.local/bin}"
SKILL_DIR=""

usage() {
    cat <<'EOF'
Usage: ./uninstall.sh [--skill-dir <dir>]

Remove the doc binary from ${DOC_INSTALL_DIR:-$HOME/.local/bin}/doc
and the doc agent skill from $HOME/.agents/skills/doc/ and
$HOME/.claude/skills/doc/.

  --skill-dir DIR   Remove the skill from DIR instead of the two
                    default locations; overrides DOC_SKILL_DIR.
  -h, --help        Show this help.

Environment: DOC_INSTALL_DIR, DOC_SKILL_DIR, HOME.
EOF
}

while [ $# -gt 0 ]; do
    case "$1" in
        --skill-dir)
            if [ $# -lt 2 ]; then
                echo "uninstall.sh: --skill-dir requires a value" >&2
                exit 2
            fi
            SKILL_DIR="$2"
            shift 2
            ;;
        --skill-dir=*)
            SKILL_DIR="${1#--skill-dir=}"
            if [ -z "$SKILL_DIR" ]; then
                echo "uninstall.sh: --skill-dir requires a value" >&2
                exit 2
            fi
            shift
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        *)
            echo "uninstall.sh: unknown argument $1" >&2
            usage >&2
            exit 2
            ;;
    esac
done

if [ -z "$SKILL_DIR" ] && [ -n "${DOC_SKILL_DIR:-}" ]; then
    SKILL_DIR="$DOC_SKILL_DIR"
fi

# Remove only the installed binary file, if present.
BIN="$INSTALL_DIR/doc"
if [ -f "$BIN" ] || [ -L "$BIN" ]; then
    rm -f "$BIN"
    echo "Removed $BIN"
fi

# Remove only SKILL.md from each skill location, then the
# location directory itself if it is now empty.
remove_skill() {
    local dir="$1"
    rm -f "$dir/SKILL.md"
    rmdir "$dir" 2>/dev/null || true
}

if [ -n "$SKILL_DIR" ]; then
    remove_skill "$SKILL_DIR"
    echo "Removed doc skill from $SKILL_DIR"
else
    remove_skill "$HOME/.agents/skills/doc"
    remove_skill "$HOME/.claude/skills/doc"
    echo "Removed doc skill from $HOME/.agents/skills/doc and $HOME/.claude/skills/doc"
fi
