#!/usr/bin/env bash
# Installs dx and offers to install Docker when missing.
set -euo pipefail

DX_REPOSITORY="${DX_REPOSITORY:-joshualawson/dx}"
INSTALL_DIR="${DX_INSTALL_DIR:-$HOME/.local/bin}"
DOCKER_INSTALL_URL="${DX_DOCKER_INSTALL_URL:-https://get.docker.com}"
TEMP_DIR=""

cleanup() {
    [ -z "$TEMP_DIR" ] || rm -rf "$TEMP_DIR"
}
trap cleanup EXIT

die() {
    echo "Error: $*" >&2
    exit 1
}

as_root() {
    if [ "$(id -u)" -eq 0 ]; then
        "$@"
    elif command -v sudo >/dev/null 2>&1; then
        sudo "$@"
    else
        die "installing Docker needs root privileges; install Docker manually and rerun this command"
    fi
}

confirm_docker_install() {
    local policy answer
    policy="${DX_INSTALL_DOCKER:-ask}"
    case "$policy" in
        1 | yes | YES | true | TRUE) return 0 ;;
        0 | no | NO | false | FALSE) return 1 ;;
        ask) ;;
        *) die "DX_INSTALL_DOCKER must be ask, yes, or no" ;;
    esac

    if ! { exec 3</dev/tty; } 2>/dev/null; then
        die "Docker is missing and no interactive terminal is available; install Docker manually or rerun with DX_INSTALL_DOCKER=yes"
    fi
    printf 'Docker is required but was not found. Install it now? [y/N] ' >/dev/tty
    read -r answer <&3 || answer=""
    exec 3<&-
    case "$answer" in
        y | Y | yes | YES) return 0 ;;
        *) return 1 ;;
    esac
}

install_docker_linux() {
    if grep -qi microsoft /proc/version 2>/dev/null; then
        die "automatic Docker installation is unavailable inside WSL; install Docker Desktop with WSL integration, then rerun this command"
    fi
    if command -v pacman >/dev/null 2>&1; then
        as_root pacman -Sy --needed --noconfirm docker
        command -v systemctl >/dev/null 2>&1 && as_root systemctl enable --now docker
        return
    fi
    if command -v apk >/dev/null 2>&1; then
        as_root apk add docker
        command -v rc-update >/dev/null 2>&1 && as_root rc-update add docker default
        command -v service >/dev/null 2>&1 && as_root service docker start
        return
    fi

    local docker_script
    docker_script="$TEMP_DIR/get-docker.sh"
    curl -fsSL "$DOCKER_INSTALL_URL" -o "$docker_script"
    as_root sh "$docker_script"
    command -v systemctl >/dev/null 2>&1 && as_root systemctl enable --now docker
}

install_docker() {
    case "$(uname -s)" in
        Darwin)
            command -v brew >/dev/null 2>&1 || die "Homebrew is required for automatic Docker Desktop installation; install Docker manually from https://docs.docker.com/desktop/setup/install/mac-install/"
            brew install --cask docker
            open -a Docker >/dev/null 2>&1 || true
            ;;
        Linux)
            install_docker_linux
            ;;
        MINGW* | MSYS* | CYGWIN*)
            command -v winget.exe >/dev/null 2>&1 || die "winget is required for automatic Docker Desktop installation; install Docker manually from https://docs.docker.com/desktop/setup/install/windows-install/"
            winget.exe install --exact --id Docker.DockerDesktop --accept-package-agreements --accept-source-agreements
            ;;
        *)
            die "automatic Docker installation is unsupported on $(uname -s); install Docker manually from https://docs.docker.com/get-docker/"
            ;;
    esac
    hash -r
}

wait_for_docker() {
    local attempts=0
    while [ "$attempts" -lt 30 ]; do
        docker info >/dev/null 2>&1 && return 0
        attempts=$((attempts + 1))
        sleep 2
    done
    return 1
}

platform() {
    case "$(uname -s)" in
        Darwin) echo darwin ;;
        Linux) echo linux ;;
        MINGW* | MSYS* | CYGWIN*) echo windows ;;
        *) die "dx has no release for $(uname -s)" ;;
    esac
}

architecture() {
    case "$(uname -m)" in
        x86_64 | amd64) echo amd64 ;;
        arm64 | aarch64) echo arm64 ;;
        *) die "dx has no release for architecture $(uname -m)" ;;
    esac
}

latest_version() {
    local final_url
    final_url="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$DX_REPOSITORY/releases/latest")"
    final_url="${final_url%/}"
    [ -n "$final_url" ] || die "could not resolve the latest dx release"
    printf '%s\n' "${final_url##*/}"
}

checksum_file() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | awk '{print $1}'
    elif command -v shasum >/dev/null 2>&1; then
        shasum -a 256 "$1" | awk '{print $1}'
    else
        die "sha256sum or shasum is required to verify the dx download"
    fi
}

install_dx() {
    local os_name arch version tag archive binary release_base expected actual staged destination
    os_name="$(platform)"
    arch="$(architecture)"
    tag="${DX_VERSION:-$(latest_version)}"
    version="${tag#v}"
    tag="v$version"
    case "$os_name" in
        windows) archive="dx_${version}_${os_name}_${arch}.zip"; binary="dx.exe" ;;
        *) archive="dx_${version}_${os_name}_${arch}.tar.gz"; binary="dx" ;;
    esac
    release_base="${DX_RELEASE_BASE:-https://github.com/$DX_REPOSITORY/releases/download/$tag}"

    echo "Downloading dx $tag for $os_name/$arch..."
    curl -fsSL "$release_base/$archive" -o "$TEMP_DIR/$archive"
    curl -fsSL "$release_base/checksums.txt" -o "$TEMP_DIR/checksums.txt"
    expected="$(awk -v name="$archive" '$2 == name {print $1}' "$TEMP_DIR/checksums.txt")"
    [ -n "$expected" ] || die "checksums.txt has no entry for $archive"
    actual="$(checksum_file "$TEMP_DIR/$archive")"
    [ "$actual" = "$expected" ] || die "checksum verification failed for $archive"

    mkdir -p "$TEMP_DIR/extract" "$INSTALL_DIR"
    case "$os_name" in
        windows)
            command -v unzip >/dev/null 2>&1 || die "unzip is required to install dx on Windows"
            unzip -q "$TEMP_DIR/$archive" -d "$TEMP_DIR/extract"
            ;;
        *) tar -xzf "$TEMP_DIR/$archive" -C "$TEMP_DIR/extract" ;;
    esac
    [ -f "$TEMP_DIR/extract/$binary" ] || die "$archive did not contain $binary"
    staged="$(mktemp "$INSTALL_DIR/.dx.XXXXXX")"
    cp "$TEMP_DIR/extract/$binary" "$staged"
    chmod +x "$staged"
    destination="$INSTALL_DIR/$binary"
    mv -f "$staged" "$destination"
    echo "Installed dx to $destination."
}

command -v curl >/dev/null 2>&1 || die "curl is required to run this installer"
TEMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/dx-install.XXXXXX")"
chmod 700 "$TEMP_DIR"

if ! command -v docker >/dev/null 2>&1; then
    if ! confirm_docker_install; then
        echo "Docker was not installed. Install it manually, then run this command again:" >&2
        echo "  https://docs.docker.com/get-docker/" >&2
        exit 1
    fi
    echo "Installing Docker..."
    install_docker
fi
command -v docker >/dev/null 2>&1 || die "Docker installation completed but the docker command is still unavailable; restart your shell and rerun this command"
if ! wait_for_docker; then
    die "Docker is installed but unavailable to the current user; start Docker or configure Docker access, then rerun this command"
fi

install_dx

if [[ ":$PATH:" != *":$INSTALL_DIR:"* ]]; then
    echo ""
    echo "Warning: $INSTALL_DIR is not in your PATH."
    echo "Add this line to your shell profile:"
    echo ""
    printf '  export PATH="%s:$PATH"\n' "$INSTALL_DIR"
fi

echo ""
echo "Done. Run 'dx doctor' to verify the installation."
