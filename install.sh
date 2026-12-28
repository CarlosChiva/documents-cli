#!/usr/bin/env bash
# Install the doc CLI and the doc agent skill.
#
# Usage:
#   ./install.sh [--claude] [--skill-dir <dir>]
#
# The binary is built with Blood and installed to
# ${DOC_INSTALL_DIR:-$HOME/.local/bin}/doc, together with
# the helper scripts scripts/doc-{check,update,uninstall}.sh.
# The agent skill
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

if ! command -v blood >/dev/null 2>&1; then
    if [ -x "$HOME/.blood/bin/blood" ]; then
        # The Blood installer puts its shim at $HOME/.blood/bin and
        # only prints the export for the user to add manually, so
        # fall back to it for this script instead of failing.
        PATH="$HOME/.blood/bin:$PATH"
        export PATH
    else
        echo 'install.sh: blood is not installed (required to build doc): not found in PATH nor at $HOME/.blood/bin' >&2
        exit 1
    fi
fi
if [ ! -f "$SKILL_SOURCE" ]; then
    echo "install.sh: skill source not found: $SKILL_SOURCE" >&2
    exit 1
fi
for helper in doc-check.sh doc-update.sh doc-uninstall.sh; do
    if [ ! -f "$SCRIPT_DIR/scripts/$helper" ]; then
        echo "install.sh: helper script not found: $SCRIPT_DIR/scripts/$helper" >&2
        exit 1
    fi
done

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
# Regenerate blood/version.blood from blood/package.blood first
# so a stale generated file is never baked into the binary.
(cd "$SCRIPT_DIR" && ./scripts/gen-version.sh)
mkdir -p "$INSTALL_DIR"
TMP_BIN="$(mktemp)"
trap 'rm -f "$TMP_BIN"' EXIT
# Fetch pinned dependencies (no-op when already cached) so a
# fresh Blood cache can still build; a fetch failure is not
# fatal here because the build may work from a warm cache.
(cd "$SCRIPT_DIR/blood" && blood pkg fetch) || true
(cd "$SCRIPT_DIR/blood" && blood build -o "$TMP_BIN")
mv "$TMP_BIN" "$INSTALL_DIR/doc"
chmod +x "$INSTALL_DIR/doc"
trap - EXIT

# Install the helper scripts alongside the binary (the
# binary locates them next to itself) and make them
# executable.
for helper in doc-check.sh doc-update.sh doc-uninstall.sh; do
    cp -f "$SCRIPT_DIR/scripts/$helper" "$INSTALL_DIR/$helper"
    chmod +x "$INSTALL_DIR/$helper"
done

mkdir -p "$SKILL_DIR"
cp -f "$SKILL_SOURCE" "$SKILL_DIR/SKILL.md"

if ! "$INSTALL_DIR/doc" --version; then
    echo "install.sh: verification failed: $INSTALL_DIR/doc --version" >&2
    exit 1
fi

echo "Installed doc to $INSTALL_DIR/doc"
echo "Installed doc helper scripts to $INSTALL_DIR"
echo "Installed doc skill to $SKILL_DIR/SKILL.md"

case ":${PATH:-}:" in
    *":$INSTALL_DIR":*)
        ;;
    *)
        echo "install.sh: warning: $INSTALL_DIR is not in your PATH"
        echo "export PATH=\"$INSTALL_DIR:\$PATH\""
        ;;
esac
