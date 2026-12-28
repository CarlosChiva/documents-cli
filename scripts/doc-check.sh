#!/bin/sh
# doc check: report whether a newer release is available.
#
# Usage: doc check
#
# Fetches the latest release from the GitHub API with curl
# and compares its tag against the local version (semver).
# Prints the local and remote versions and whether an update
# is available, the versions are equal, or the local version
# is newer. Exit 0 in all three cases; exit 2 on usage,
# network, HTTP or parse errors, missing curl, invalid
# versions, or empty API base.
#
# Environment: DOC_API_BASE (default https://api.github.com),
# DOC_REPO (default CarlosChiva/documents-cli), DOC_VERSION
# (default: the sibling doc binary's --version, else 0.1.3).

usage() {
    cat <<'EOF'
Usage: doc check

Check whether a newer release is available on GitHub by
comparing the compiled version against the latest release.
Prints the local and remote versions and whether an update is
available, the versions are equal, or the local version is
newer. Exit 0 in all three cases; exit 2 on usage, network,
HTTP or parse errors, missing curl, invalid versions, or
empty API base.

The repository defaults to CarlosChiva/documents-cli;
override it with DOC_REPO=owner/name.
EOF
}

for arg in "$@"; do
    case "$arg" in
        -h|--help)
            usage
            exit 0
            ;;
        -*)
            echo "doc check: unknown flag $arg" >&2
            exit 2
            ;;
        *)
            echo "doc check: unexpected argument $arg" >&2
            exit 2
            ;;
    esac
done

# curl_fetch URL [curl args...]: fetch with curl, restricting
# protocols to https (and https redirects) except for local
# test servers on 127.0.0.1/localhost.
curl_fetch() {
    case "$1" in
        http://127.0.0.1:|http://127.0.0.1/|http://localhost:|http://localhost/)
            curl -fsSL --max-time 30 "$@"
            ;;
        *)
            curl -fsSL --proto https --proto-redir https --max-time 30 "$@"
            ;;
    esac
}

API_BASE="${DOC_API_BASE:-https://api.github.com}"
# Strip trailing slashes.
while [ "${API_BASE%/}" != "$API_BASE" ]; do
    API_BASE="${API_BASE%/}"
done
if [ -z "$API_BASE" ]; then
    echo "doc check: empty API base URL" >&2
    exit 2
fi

REPO="${DOC_REPO:-CarlosChiva/documents-cli}"
case "$REPO" in
    */*/*|/*|*/)
        echo "doc check: invalid DOC_REPO $REPO: want owner/name" >&2
        exit 2
        ;;
    */*)
        owner="${REPO%%/*}"
        name="${REPO#*/}"
        if [ -z "$owner" ] || [ -z "$name" ]; then
            echo "doc check: invalid DOC_REPO $REPO: want owner/name" >&2
            exit 2
        fi
        ;;
    *)
        echo "doc check: invalid DOC_REPO $REPO: want owner/name" >&2
        exit 2
        ;;
esac

# Local version: DOC_VERSION wins; otherwise ask the sibling
# doc binary; fall back to the compiled default.
LOCAL=""
if [ -n "${DOC_VERSION:-}" ]; then
    LOCAL="$DOC_VERSION"
else
    SELF_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" 2>/dev/null && pwd)"
    if [ -n "$SELF_DIR" ] && [ -x "$SELF_DIR/doc" ]; then
        version_output="$("$SELF_DIR/doc" --version 2>/dev/null)" || version_output=""
        case "$version_output" in
            "doc "*)
                LOCAL="${version_output#doc }"
                ;;
        esac
    fi
    if [ -z "$LOCAL" ]; then
        LOCAL="0.1.3"
    fi
fi

if ! command -v curl >/dev/null 2>&1; then
    echo "doc check: curl is not installed (required to check for updates)" >&2
    exit 2
fi

URL="$API_BASE/repos/$REPO/releases/latest"
if ! response="$(curl_fetch "$URL")"; then
    echo "doc check: cannot fetch latest release from $URL" >&2
    exit 2
fi

# Extract tag_name without jq: first "tag_name": "X" pair.
REMOTE="$(printf '%s' "$response" | grep -o '"tag_name"[[:space:]]*:[[:space:]]*"[^"]*"' | head -n 1 | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')"
REMOTE="${REMOTE#v}"
if [ -z "$REMOTE" ]; then
    echo "doc check: release response has no tag_name" >&2
    exit 2
fi

# parse_semver VERSION -> sets NUM1 NUM2 NUM3, or returns 1.
parse_semver() {
    v="${1#v}"
    case "$v" in
        *[!0-9.]*|.|*..*|.*|*.|*.*.*.*)
            return 1
            ;;
    esac
    NUM1="${v%%.*}"
    rest="${v#*.}"
    NUM2="${rest%%.*}"
    NUM3="${rest#*.}"
    if [ "${#NUM1}" -gt 9 ] || [ "${#NUM2}" -gt 9 ] || [ "${#NUM3}" -gt 9 ]; then
        return 1
    fi
    case "$NUM1$NUM2$NUM3" in
        *[!0-9]*|"")
            return 1
            ;;
    esac
    # Exactly three parts: rest must still contain the dot split.
    case "$v" in
        *.*.*)
            ;;
        *)
            return 1
            ;;
    esac
    return 0
}

if ! parse_semver "$LOCAL"; then
    echo "doc check: invalid local version $LOCAL" >&2
    exit 2
fi
LOCAL_NUMBERS="$NUM1 $NUM2 $NUM3"
if ! parse_semver "$REMOTE"; then
    echo "doc check: invalid remote version $REMOTE" >&2
    exit 2
fi
REMOTE_NUMBERS="$NUM1 $NUM2 $NUM3"

set -- $LOCAL_NUMBERS
LOCAL1=$1; LOCAL2=$2; LOCAL3=$3
set -- $REMOTE_NUMBERS
REMOTE1=$1; REMOTE2=$2; REMOTE3=$3

echo "local: $LOCAL"
echo "remote: $REMOTE"
if [ "$LOCAL1" -ne "$REMOTE1" ]; then
    if [ "$LOCAL1" -lt "$REMOTE1" ]; then
        echo "update available"
    else
        echo "local is newer"
    fi
elif [ "$LOCAL2" -ne "$REMOTE2" ]; then
    if [ "$LOCAL2" -lt "$REMOTE2" ]; then
        echo "update available"
    else
        echo "local is newer"
    fi
elif [ "$LOCAL3" -ne "$REMOTE3" ]; then
    if [ "$LOCAL3" -lt "$REMOTE3" ]; then
        echo "update available"
    else
        echo "local is newer"
    fi
else
    echo "up to date"
fi
exit 0
