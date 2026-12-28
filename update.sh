#!/usr/bin/env bash
# Update an installed doc from a Git checkout.
#
# Usage:
#   ./update.sh [--claude] [--skill-dir <dir>]
#
# Pulls the checkout with `git pull --ff-only`, then reinstalls by
# delegating to ./install.sh with the same arguments (no build or
# skill-copy logic is duplicated here), and verifies the installed
# binary with --version. The accepted flags are exactly install.sh's:
# --claude, --skill-dir <dir>, --skill-dir=<dir>, and -h/--help.
# Environment: DOC_INSTALL_DIR, DOC_SKILL_DIR, HOME (inherited by
# install.sh).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INSTALL_DIR="${DOC_INSTALL_DIR:-$HOME/.local/bin}"

usage() {
    cat <<'EOF'
Usage: ./update.sh [--claude] [--skill-dir <dir>]

Pull the Git checkout with `git pull --ff-only` and reinstall doc
by delegating to ./install.sh, then verify with --version.

  --claude          Install the skill for Claude instead of the
                    default agents location (forwarded to
                    install.sh).
  --skill-dir DIR   Install the skill into DIR (the directory that
                    will hold SKILL.md); overrides the default and
                    DOC_SKILL_DIR (forwarded to install.sh).
  -h, --help        Show this help.

Environment: DOC_INSTALL_DIR, DOC_SKILL_DIR, HOME.
EOF
}

# Validate arguments before pulling, so a bad flag never leaves a
# pulled-but-not-installed checkout. Preserve "$@" for forwarding.
ARGS=("$@")
while [ $# -gt 0 ]; do
    case "$1" in
        --claude)
            shift
            ;;
        --skill-dir)
            if [ $# -lt 2 ]; then
                echo "update.sh: --skill-dir requires a value" >&2
                exit 2
            fi
            shift 2
            ;;
        --skill-dir=*)
            if [ -z "${1#--skill-dir=}" ]; then
                echo "update.sh: --skill-dir requires a value" >&2
                exit 2
            fi
            shift
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        *)
            echo "update.sh: unknown argument $1" >&2
            usage >&2
            exit 2
            ;;
    esac
done
if [ "${#ARGS[@]}" -gt 0 ]; then
    set -- "${ARGS[@]}"
fi

if ! command -v git >/dev/null 2>&1; then
    echo "update.sh: git is not installed (required to update)" >&2
    exit 1
fi
if ! command -v blood >/dev/null 2>&1; then
    if [ -x "$HOME/.blood/bin/blood" ]; then
        # The Blood installer puts its shim at $HOME/.blood/bin and
        # only prints the export for the user to add manually, so
        # fall back to it for this script instead of failing.
        PATH="$HOME/.blood/bin:$PATH"
        export PATH
    else
        echo 'update.sh: blood is not installed (required to build doc): not found in PATH nor at $HOME/.blood/bin' >&2
        exit 1
    fi
fi
if ! git -C "$SCRIPT_DIR" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    echo "update.sh: not a Git work tree (downloaded archives cannot be updated)" >&2
    exit 1
fi
if [ ! -x "$SCRIPT_DIR/install.sh" ]; then
    echo "update.sh: install.sh is missing or not executable: $SCRIPT_DIR/install.sh" >&2
    exit 1
fi
if ! git -C "$SCRIPT_DIR" symbolic-ref -q HEAD >/dev/null 2>&1; then
    echo "update.sh: HEAD is detached" >&2
    exit 1
fi
if [ -n "$(git -C "$SCRIPT_DIR" status --porcelain --untracked-files=no)" ]; then
    echo "update.sh: tracked tree is dirty; commit or stash before updating" >&2
    exit 1
fi
if ! git -C "$SCRIPT_DIR" rev-parse --abbrev-ref --symbolic-full-name '@{upstream}' >/dev/null 2>&1; then
    echo "update.sh: no upstream is configured for the current branch" >&2
    exit 1
fi

if ! git -C "$SCRIPT_DIR" pull --ff-only; then
    echo "update.sh: git pull --ff-only failed" >&2
    exit 1
fi

if ! "$SCRIPT_DIR/install.sh" "$@"; then
    echo "update.sh: install.sh failed" >&2
    exit 1
fi

"$INSTALL_DIR/doc" --version
