#!/bin/sh
# doc update: download and install the latest release.
#
# Usage: doc update [--check]
#
# Fetches the latest release from the GitHub API with curl,
# downloads the matching prebuilt binary, the helper scripts
# doc-check.sh, doc-update.sh and doc-uninstall.sh, and
# checksums.txt, verifies the SHA-256 of every file before
# touching the installation, installs the helper scripts
# alongside the binary, then replaces the installed binary
# with a .bak backup and verifies --version (restoring the
# backup on failure). --check only reports, like doc check.
#
# Exit 0 on success or when already up to date; exit 1 only
# when --check finds no sibling doc-check.sh; exit 2 on usage,
# network/HTTP/parse errors, missing curl, invalid versions,
# empty API base, unsupported OS/architecture, or when an
# asset, helper-script asset or checksums.txt is missing;
# exit 4 on download, checksum, installation or verification
# failures (including verification failure after restoring
# the previous binary).
#
# Environment: DOC_API_BASE, DOC_REPO, DOC_VERSION,
# DOC_INSTALL_DIR (default $HOME/.local/bin).

usage() {
    cat <<'EOF'
Usage: doc update [--check]

Download the latest release from GitHub, verify its SHA-256
against checksums.txt, and install it as doc in
DOC_INSTALL_DIR (default $HOME/.local/bin). If the compiled
version is already the latest or newer, prints the status
and exits 0 without downloading.

--check only reports whether an update is available, like
doc check, and downloads nothing. Exit 0 on success or when
already up to date; exit 1 only when --check finds no
sibling doc-check.sh; exit 2 on usage, network/HTTP/parse
errors, missing curl, invalid versions, empty API base,
unsupported OS/architecture, or when an asset, helper-script
asset or checksums.txt is missing; exit 4 on download,
checksum, installation or verification failures (including
verification failure after restoring the previous binary).

The repository defaults to CarlosChiva/documents-cli;
override it with DOC_REPO=owner/name.
EOF
}

CHECK_ONLY=0
for arg in "$@"; do
    case "$arg" in
        -h|--help)
            usage
            exit 0
            ;;
        --check)
            CHECK_ONLY=1
            ;;
        -*)
            echo "doc update: unknown flag $arg" >&2
            exit 2
            ;;
        *)
            echo "doc update: unexpected argument $arg" >&2
            exit 2
            ;;
    esac
done

SELF_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" 2>/dev/null && pwd)"
if [ "$CHECK_ONLY" -eq 1 ]; then
    if [ -n "$SELF_DIR" ] && [ -f "$SELF_DIR/doc-check.sh" ]; then
        exec sh "$SELF_DIR/doc-check.sh"
    fi
    echo "doc update: helper script doc-check.sh not found" >&2
    exit 1
fi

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
while [ "${API_BASE%/}" != "$API_BASE" ]; do
    API_BASE="${API_BASE%/}"
done
if [ -z "$API_BASE" ]; then
    echo "doc update: empty API base URL" >&2
    exit 2
fi

REPO="${DOC_REPO:-CarlosChiva/documents-cli}"
case "$REPO" in
    */*/*|/*|*/)
        echo "doc update: invalid DOC_REPO $REPO: want owner/name" >&2
        exit 2
        ;;
    */*)
        owner="${REPO%%/*}"
        name="${REPO#*/}"
        if [ -z "$owner" ] || [ -z "$name" ]; then
            echo "doc update: invalid DOC_REPO $REPO: want owner/name" >&2
            exit 2
        fi
        ;;
    *)
        echo "doc update: invalid DOC_REPO $REPO: want owner/name" >&2
        exit 2
        ;;
esac

LOCAL=""
if [ -n "${DOC_VERSION:-}" ]; then
    LOCAL="$DOC_VERSION"
elif [ -n "$SELF_DIR" ] && [ -x "$SELF_DIR/doc" ]; then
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

if ! command -v curl >/dev/null 2>&1; then
    echo "doc update: curl is not installed (required to download updates)" >&2
    exit 2
fi

URL="$API_BASE/repos/$REPO/releases/latest"
if ! response="$(curl_fetch "$URL")"; then
    echo "doc update: cannot fetch latest release from $URL" >&2
    exit 2
fi

REMOTE="$(printf '%s' "$response" | grep -o '"tag_name"[[:space:]]*:[[:space:]]*"[^"]*"' | head -n 1 | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')"
REMOTE="${REMOTE#v}"
if [ -z "$REMOTE" ]; then
    echo "doc update: release response has no tag_name" >&2
    exit 2
fi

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
    echo "doc update: invalid local version $LOCAL" >&2
    exit 2
fi
LOCAL_NUMBERS="$NUM1 $NUM2 $NUM3"
if ! parse_semver "$REMOTE"; then
    echo "doc update: invalid remote version $REMOTE" >&2
    exit 2
fi
REMOTE_NUMBERS="$NUM1 $NUM2 $NUM3"
set -- $LOCAL_NUMBERS
LOCAL1=$1; LOCAL2=$2; LOCAL3=$3
set -- $REMOTE_NUMBERS
REMOTE1=$1; REMOTE2=$2; REMOTE3=$3

echo "local: $LOCAL"
echo "remote: $REMOTE"
if [ "$LOCAL1" -eq "$REMOTE1" ] && [ "$LOCAL2" -eq "$REMOTE2" ] && [ "$LOCAL3" -eq "$REMOTE3" ]; then
    echo "up to date"
    exit 0
fi
if [ "$LOCAL1" -gt "$REMOTE1" ] || { [ "$LOCAL1" -eq "$REMOTE1" ] && [ "$LOCAL2" -gt "$REMOTE2" ]; } || { [ "$LOCAL1" -eq "$REMOTE1" ] && [ "$LOCAL2" -eq "$REMOTE2" ] && [ "$LOCAL3" -gt "$REMOTE3" ]; }; then
    echo "local is newer"
    exit 0
fi
echo "update available"

# Platform: GitHub release asset names use lower-case OS/arch.
case "$(uname -s 2>/dev/null)" in
    Darwin) OS="darwin" ;;
    Linux) OS="linux" ;;
    *)
        echo "doc update: unsupported OS $(uname -s 2>/dev/null)" >&2
        exit 2
        ;;
esac
case "$(uname -m 2>/dev/null)" in
    x86_64|amd64) ARCH="amd64" ;;
    aarch64|arm64) ARCH="arm64" ;;
    *)
        echo "doc update: unsupported architecture $(uname -m 2>/dev/null)" >&2
        exit 2
        ;;
esac

ASSET="doc_${REMOTE}_${OS}_${ARCH}"

# asset_url NAME: browser_download_url of the asset named NAME,
# or empty when the release has no such asset. Only "name" and
# "browser_download_url" tokens inside the "assets" array are
# collected: the scan enters the gate on "assets" and stops at
# "tarball_url", so the top-level release "name" (e.g.
# "v0.1.3") cannot shift the pairing. Within the array, the
# i-th "name" and the i-th "browser_download_url" belong to
# the same asset, so pairing by occurrence order works whether
# the API puts browser_download_url before or after name, in
# pretty-printed or compact JSON.
asset_url() {
    printf '%s' "$response" | awk -v want="$1" '
        {
            rest = $0
            while (match(rest, /"assets"[[:space:]]*:|"tarball_url"[[:space:]]*:|"name"[[:space:]]*:|"browser_download_url"[[:space:]]*:/)) {
                key = substr(rest, RSTART, RLENGTH)
                if (index(key, "\"assets\"") == 1) {
                    in_assets = 1
                    rest = substr(rest, RSTART + RLENGTH)
                    continue
                }
                if (index(key, "\"tarball_url\"") == 1) {
                    in_assets = 0
                    break
                }
                if (!in_assets) {
                    rest = substr(rest, RSTART + RLENGTH)
                    continue
                }
                start = RSTART
                if (index(key, "\"name\"") == 1) {
                    if (!match(substr(rest, start), /"name"[[:space:]]*:[[:space:]]*"[^"]*"/)) {
                        break
                    }
                    tok = substr(rest, start, RLENGTH)
                    sub(/^[^"]*"name"[[:space:]]*:[[:space:]]*"/, "", tok)
                    sub(/".*$/, "", tok)
                    names[n++] = tok
                    rest = substr(rest, start + RLENGTH)
                } else {
                    if (!match(substr(rest, start), /"browser_download_url"[[:space:]]*:[[:space:]]*"[^"]*"/)) {
                        break
                    }
                    tok = substr(rest, start, RLENGTH)
                    sub(/^[^"]*"browser_download_url"[[:space:]]*:[[:space:]]*"/, "", tok)
                    sub(/".*$/, "", tok)
                    urls[u++] = tok
                    rest = substr(rest, start + RLENGTH)
                }
            }
        }
        END {
            for (i = 0; i < n; i++) {
                if (names[i] == want && i < u) {
                    print urls[i]
                    exit
                }
            }
        }'
}

ASSET_URL="$(asset_url "$ASSET")"
if [ -z "$ASSET_URL" ]; then
    echo "doc update: asset $ASSET not found in latest release" >&2
    exit 2
fi
CHECKSUMS_URL="$(asset_url "checksums.txt")"
if [ -z "$CHECKSUMS_URL" ]; then
    echo "doc update: checksums.txt not found in latest release" >&2
    exit 2
fi
# The helper scripts are OS/arch-independent release assets,
# resolved by name only, like checksums.txt. A missing helper
# asset is exit 2, same as a missing binary asset.
DOC_CHECK_URL="$(asset_url "doc-check.sh")"
if [ -z "$DOC_CHECK_URL" ]; then
    echo "doc update: asset doc-check.sh not found in latest release" >&2
    exit 2
fi
DOC_UPDATE_URL="$(asset_url "doc-update.sh")"
if [ -z "$DOC_UPDATE_URL" ]; then
    echo "doc update: asset doc-update.sh not found in latest release" >&2
    exit 2
fi
DOC_UNINSTALL_URL="$(asset_url "doc-uninstall.sh")"
if [ -z "$DOC_UNINSTALL_URL" ]; then
    echo "doc update: asset doc-uninstall.sh not found in latest release" >&2
    exit 2
fi

WORK="$(mktemp -d)" || exit 4
trap 'rm -rf "$WORK"' EXIT

# file_checksum FILE LABEL: print the hex SHA-256 of FILE,
# exiting 4 when no checksum tool is available or the result
# is not a hex digest.
file_checksum() {
    if command -v sha256sum >/dev/null 2>&1; then
        file_checksum_result="$(sha256sum "$1" | awk '{ print $1 }')"
    elif command -v shasum >/dev/null 2>&1; then
        file_checksum_result="$(shasum -a 256 "$1" | awk '{ print $1 }')"
    else
        echo "doc update: neither sha256sum nor shasum is installed" >&2
        exit 4
    fi
    case "$file_checksum_result" in
        ""|*[!0-9a-fA-F]*)
            echo "doc update: cannot compute checksum for $2" >&2
            exit 4
            ;;
    esac
    printf '%s\n' "$file_checksum_result"
}

# download_and_verify URL NAME: download URL to "$WORK/NAME"
# and verify its SHA-256 against "$WORK/checksums.txt",
# exiting 4 on download, missing-entry or checksum failures.
download_and_verify() {
    if ! curl_fetch "$1" -o "$WORK/$2"; then
        echo "doc update: cannot download $2" >&2
        exit 4
    fi
    expected="$(awk -v asset="$2" '$2 == asset { print $1; exit }' "$WORK/checksums.txt")"
    if [ -z "$expected" ]; then
        echo "doc update: no checksum entry for $2 in checksums.txt" >&2
        exit 4
    fi
    actual="$(file_checksum "$WORK/$2" "$2")"
    actual_lower="$(printf '%s' "$actual" | tr 'A-F' 'a-f')"
    expected_lower="$(printf '%s' "$expected" | tr 'A-F' 'a-f')"
    if [ "$actual_lower" != "$expected_lower" ]; then
        echo "doc update: checksum mismatch for $2: expected $expected, got $actual" >&2
        exit 4
    fi
}

if ! curl_fetch "$CHECKSUMS_URL" -o "$WORK/checksums.txt"; then
    echo "doc update: cannot download checksums.txt" >&2
    exit 4
fi
# Every asset must have a checksum entry before any of them
# is downloaded, so a bad checksums.txt never touches the
# installation.
for asset_name in "$ASSET" doc-check.sh doc-update.sh doc-uninstall.sh; do
    if [ -z "$(awk -v asset="$asset_name" '$2 == asset { print $1; exit }' "$WORK/checksums.txt")" ]; then
        echo "doc update: no checksum entry for $asset_name in checksums.txt" >&2
        exit 4
    fi
done

# Download and verify the binary and all three helper scripts
# before touching the installation.
download_and_verify "$ASSET_URL" "$ASSET"
for helper in doc-check.sh doc-update.sh doc-uninstall.sh; do
    case "$helper" in
        doc-check.sh) helper_url="$DOC_CHECK_URL" ;;
        doc-update.sh) helper_url="$DOC_UPDATE_URL" ;;
        doc-uninstall.sh) helper_url="$DOC_UNINSTALL_URL" ;;
    esac
    download_and_verify "$helper_url" "$helper"
done

if [ -n "${DOC_INSTALL_DIR:-}" ]; then
    INSTALL_DIR="$DOC_INSTALL_DIR"
elif [ -n "${HOME:-}" ]; then
    INSTALL_DIR="$HOME/.local/bin"
else
    echo "doc update: cannot determine install directory" >&2
    exit 4
fi
if ! mkdir -p "$INSTALL_DIR"; then
    echo "doc update: cannot create install directory $INSTALL_DIR" >&2
    exit 4
fi

# Install the verified helper scripts alongside the binary
# first (no backup needed); a failure here exits 4 before
# the binary is touched. Each helper goes through a temp
# file in the install directory followed by mv (rename),
# never cp over the destination: doc-update.sh overwrites
# itself while the shell is executing it, and a truncating
# cp could corrupt the running script.
for helper in doc-check.sh doc-update.sh doc-uninstall.sh; do
    tmp_helper="$(mktemp "$INSTALL_DIR/.${helper}.XXXXXX")" || exit 4
    if ! cp -f "$WORK/$helper" "$tmp_helper" || ! chmod 755 "$tmp_helper"; then
        rm -f "$tmp_helper"
        echo "doc update: cannot install $helper" >&2
        exit 4
    fi
    if ! mv -f "$tmp_helper" "$INSTALL_DIR/$helper"; then
        rm -f "$tmp_helper"
        echo "doc update: cannot install $helper" >&2
        exit 4
    fi
done

TARGET="$INSTALL_DIR/doc"
BACKUP="$TARGET.bak"
if [ -e "$TARGET" ] || [ -L "$TARGET" ]; then
    if [ -d "$TARGET" ] && [ ! -L "$TARGET" ]; then
        echo "doc update: $TARGET is a directory" >&2
        exit 4
    fi
    if ! cp -p "$TARGET" "$BACKUP"; then
        echo "doc update: cannot back up current binary" >&2
        exit 4
    fi
    HAD_BACKUP=1
else
    HAD_BACKUP=0
fi

TMP_BIN="$(mktemp "$INSTALL_DIR/.doc.XXXXXX")" || exit 4
if ! cp -f "$WORK/$ASSET" "$TMP_BIN" || ! chmod 755 "$TMP_BIN"; then
    rm -f "$TMP_BIN"
    [ "$HAD_BACKUP" -eq 1 ] && rm -f "$BACKUP"
    echo "doc update: cannot stage new binary" >&2
    exit 4
fi
if ! mv -f "$TMP_BIN" "$TARGET"; then
    rm -f "$TMP_BIN"
    if [ "$HAD_BACKUP" -eq 1 ]; then
        mv -f "$BACKUP" "$TARGET" 2>/dev/null || cp -p "$BACKUP" "$TARGET" 2>/dev/null || true
    else
        rm -f "$TARGET"
    fi
    echo "doc update: cannot install new binary" >&2
    exit 4
fi

# Verify the installed binary reports the remote version.
installed_output="$("$TARGET" --version 2>/dev/null)" || installed_output=""
installed_output="$(printf '%s' "$installed_output" | tr -d '\n' | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')"
if [ "$installed_output" != "doc $REMOTE" ]; then
    if [ "$HAD_BACKUP" -eq 1 ]; then
        mv -f "$BACKUP" "$TARGET" 2>/dev/null || cp -p "$BACKUP" "$TARGET" 2>/dev/null || true
    else
        rm -f "$TARGET"
    fi
    echo "doc update: installed binary verification failed; restored previous version" >&2
    exit 4
fi
[ "$HAD_BACKUP" -eq 1 ] && rm -f "$BACKUP"
echo "updated doc to $REMOTE"
exit 0
