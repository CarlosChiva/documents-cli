#!/usr/bin/env bash
# Install the doc CLI and the doc agent skill.
#
# Usage:
#   ./install.sh [--claude] [--skill-dir <dir>]
#
# The binary is built with Go and installed to
# ${DOC_INSTALL_DIR:-$HOME/.local/bin}/doc. The agent skill
# (skills/doc/SKILL.md) is installed to exactly one location:
# $HOME/.agents/skills/doc/ by default, or
# $HOME/.claude/skills/doc/ with --claude. --skill-dir (or the
# DOC_SKILL_DIR environment variable) overrides the skill
# destination directory, which is the directory that will hold
# SKILL.md. Reinstalling overwrites the skill.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INSTALL_DIR="${DOC_INSTALL_DIR:-$HOME/.local/bin}"
SKILL_SOURCE="$SCRIPT_DIR/skills/doc/SKILL.md"
USE_CLAUDE=0
SKILL_DIR=""

usage() {
    cat <<'EOF'
Usage: ./install.sh [--claude] [--skill-dir <dir>]

Build and install doc to ${DOC_INSTALL_DIR:-$HOME/.local/bin}/doc,
and install the doc agent skill to $HOME/.agents/skills/doc/
(or $HOME/.claude/skills/doc/ with --claude).

  --claude          Install the skill for Claude instead of the
                    default agents location.
  --skill-dir DIR   Install the skill into DIR (the directory that
                    will hold SKILL.md); overrides the default and
                    DOC_SKILL_DIR.
  -h, --help        Show this help.

Environment: DOC_INSTALL_DIR, DOC_SKILL_DIR, HOME.
EOF
}

while [ $# -gt 0 ]; do
    case "$1" in
        --claude)
            USE_CLAUDE=1
            shift
            ;;
        --skill-dir)
            if [ $# -lt 2 ]; then
                echo "install.sh: --skill-dir requires a value" >&2
                exit 2
            fi
            SKILL_DIR="$2"
            shift 2
            ;;
        --skill-dir=*)
            SKILL_DIR="${1#--skill-dir=}"
            if [ -z "$SKILL_DIR" ]; then
                echo "install.sh: --skill-dir requires a value" >&2
                exit 2
            fi
            shift
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        *)
            echo "install.sh: unknown argument $1" >&2
            usage >&2
            exit 2
            ;;
    esac
done

if ! command -v go >/dev/null 2>&1; then
    echo "install.sh: go is not installed (required to build doc)" >&2
    exit 1
fi
if [ ! -f "$SKILL_SOURCE" ]; then
    echo "install.sh: skill source not found: $SKILL_SOURCE" >&2
    exit 1
fi

# Resolve the single skill destination.
if [ -z "$SKILL_DIR" ] && [ -n "${DOC_SKILL_DIR:-}" ]; then
    SKILL_DIR="$DOC_SKILL_DIR"
fi
if [ -z "$SKILL_DIR" ]; then
    if [ "$USE_CLAUDE" -eq 1 ]; then
        SKILL_DIR="$HOME/.claude/skills/doc"
    else
        SKILL_DIR="$HOME/.agents/skills/doc"
    fi
fi

# Build to a temporary file, then install atomically.
mkdir -p "$INSTALL_DIR"
TMP_BIN="$(mktemp)"
trap 'rm -f "$TMP_BIN"' EXIT
(cd "$SCRIPT_DIR" && go build -o "$TMP_BIN" ./cmd/doc)
mv "$TMP_BIN" "$INSTALL_DIR/doc"
chmod +x "$INSTALL_DIR/doc"
trap - EXIT

mkdir -p "$SKILL_DIR"
cp -f "$SKILL_SOURCE" "$SKILL_DIR/SKILL.md"

echo "Installed doc to $INSTALL_DIR/doc"
echo "Installed doc skill to $SKILL_DIR/SKILL.md"
