#!/bin/sh
set -e

usage() {
  this=$1
  cat <<EOF
$this: download binaries for OVHcloud CLI

Usage: $this [-b <bindir>] [-d] [<tag>]
  -b sets bindir or installation directory, Defaults to ./bin
  -d turns on debug logging
   <tag> is a tag from
   https://github.com/ovh/ovhcloud-cli/releases
   If tag is missing, then the latest will be used.

EOF
  exit 2
}

parse_args() {
  [ "$BINDIR" ] || for dir in "$XDG_BIN_HOME" "$HOME/.local/bin"; do
    if [ -d "$dir" ]; then
      BINDIR=$dir
      break
    fi
  done
  BINDIR=${BINDIR:-bin}
  while getopts "b:dh?x" arg; do
    case "$arg" in
      b) BINDIR="$OPTARG" ;;
      d) log_set_priority 10 ;;
      h | \?) usage "$0" ;;
      x) set -x ;;
    esac
  done
  shift $((OPTIND - 1))
  TAG=$1
}

verify_checksum() {
  expected=$(awk -v filename="$TARBALL" '
    $2 == filename {
      if (NF != 2 || length($1) != 64 || $1 ~ /[^0-9a-fA-F]/) {
        invalid = 1
        next
      }
      hash = tolower($1)
      matches++
    }
    END {
      if (invalid || matches != 1) exit 1
      print hash
    }
  ' "$tmpdir/$CHECKSUMS") || {
    log_crit "missing or invalid checksum for $TARBALL"
    return 1
  }

  if is_command sha256sum; then
    actual=$(sha256sum "$tmpdir/$TARBALL") || return 1
  elif is_command shasum; then
    actual=$(shasum -a 256 "$tmpdir/$TARBALL") || return 1
  else
    log_crit "checksum verification requires sha256sum or shasum"
    return 1
  fi
  actual=${actual%% *}
  if [ "$actual" != "$expected" ]; then
    log_crit "checksum mismatch for $TARBALL"
    return 1
  fi
}

execute() (
  tmpdir=$(mktemp -d)
  trap 'rm -rf "$tmpdir"' 0
  trap 'exit 1' 1 2 15
  log_debug "downloading files into ${tmpdir}"
  http_download "${tmpdir}/${TARBALL}" "${TARBALL_URL}"
  http_download "${tmpdir}/${CHECKSUMS}" "${GITHUB_DOWNLOAD}/${TAG}/${CHECKSUMS}"
  verify_checksum
  (cd "${tmpdir}" && untar "${TARBALL}")
  [ -d "$BINDIR" ] || install -d "$BINDIR"
  if [ "$OS" = "windows" ]; then
    BINARY="${BINARY}.exe"
  fi
  install "$tmpdir/$BINARY" "$BINDIR"
  log_info "installed ${BINDIR%/}/$BINARY"
)

tag_to_version() {
  if [ -z "${TAG}" ]; then
    log_info "checking GitHub for latest tag"
  else
    log_info "checking GitHub for tag '${TAG}'"
  fi
  REALTAG=$(github_release "$OWNER/$REPO" "${TAG}") && true
  if test -z "$REALTAG"; then
    log_crit "unable to find '${TAG}' - use 'latest' or see https://github.com/${PREFIX}/releases for details"
    exit 1
  fi
  # if version starts with 'v', remove it
  TAG="$REALTAG"
  VERSION=${TAG#v}
}

adjust_format() {
  # change format (tar.gz or zip) based on OS
  case ${OS} in
    windows) FORMAT=zip ;;
  esac
  true
}

cat /dev/null <<EOF
------------------------------------------------------------------------
https://github.com/client9/shlib - portable posix shell functions
Public domain - http://unlicense.org
https://github.com/client9/shlib/blob/HEAD/LICENSE.md
but credit (and pull requests) appreciated.
------------------------------------------------------------------------
EOF
is_command() {
  command -v "$1" >/dev/null
}
echoerr() {
  echo "$@" 1>&2
}
_logp=6
log_set_priority() {
  _logp="$1"
}
log_priority() {
  if test -z "$1"; then
    echo "$_logp"
    return
  fi
  [ "$1" -le "$_logp" ]
}
log_tag() {
  case $1 in
    0) echo "emerg" ;;
    1) echo "alert" ;;
    2) echo "crit" ;;
    3) echo "err" ;;
    4) echo "warning" ;;
    5) echo "notice" ;;
    6) echo "info" ;;
    7) echo "debug" ;;
    *) echo "$1" ;;
  esac
}
log_debug() {
  log_priority 7 || return 0
  echoerr "$(log_prefix)" "$(log_tag 7)" "$@"
}
log_info() {
  log_priority 6 || return 0
  echoerr "$(log_prefix)" "$(log_tag 6)" "$@"
}
log_err() {
  log_priority 3 || return 0
  echoerr "$(log_prefix)" "$(log_tag 3)" "$@"
}
log_crit() {
  log_priority 2 || return 0
  echoerr "$(log_prefix)" "$(log_tag 2)" "$@"
}
uname_os() {
  os=$(uname -s | tr '[:upper:]' '[:lower:]')
  case "$os" in
    msys*) os="Windows" ;;
    mingw*) os="Windows" ;;
    cygwin*) os="Windows" ;;
    win*) os="Windows" ;;
    sunos) [ "$(uname -o)" = "illumos" ] && os=illumos ;;
  esac
  echo $(uname -s)
}

uname_os_check() {
  os=$(uname_os)
  case "$os" in
    Darwin) return 0 ;;
    Linux) return 0 ;;
    Windows) return 0 ;;
  esac
  log_crit "uname_os_check '$(uname -s)' got converted to '$os' which is not a GOOS value."
  return 1
}

untar() {
  tarball=$1
  case "${tarball}" in
    *.tar.gz | *.tgz) tar --no-same-owner -xzf "${tarball}" ;;
    *.tar) tar --no-same-owner -xf "${tarball}" ;;
    *.zip) unzip "${tarball}" ;;
    *)
      log_err "untar unknown archive format for ${tarball}"
      return 1
      ;;
  esac
}

http_download_curl() {
  local_file=$1
  source_url=$2
  header=$3

  if [ -z "$header" ]; then
    code=$(curl -w '%{http_code}' -sL -o "$local_file" "$source_url")
  else
    code=$(curl -w '%{http_code}' -sL -H "$header" -o "$local_file" "$source_url")
  fi
  if [ "$code" != "200" ]; then
    log_err "http_download_curl received HTTP status $code"
    return 1
  fi
  return 0
}

http_download_wget() {
  local_file=$1
  source_url=$2
  header=$3
  local wget_output
  local code
  if [ -z "$header" ]; then
    wget_output=$(wget --server-response --quiet -O "$local_file" "$source_url" 2>&1)
  else
    wget_output=$(wget --server-response --quiet --header "$header" -O "$local_file" "$source_url" 2>&1)
  fi
  local wget_exit=$?
  if [ $wget_exit -ne 0 ]; then
    log_err "http_download_wget failed: wget exited with status $wget_exit"
    return 1
  fi
  code=$(echo "$wget_output" | awk '/^  HTTP/{print $2}' | tail -n1)
  if [ "$code" != "200" ]; then
    log_err "http_download_wget received HTTP status $code"
    return 1
  fi
  return 0
}

http_download() {
  log_debug "http_download $2"
  if is_command curl; then
    http_download_curl "$@"
    return
  elif is_command wget; then
    http_download_wget "$@"
    return
  fi
  log_crit "http_download unable to find wget or curl"
  return 1
}

http_copy() {
  tmp=$(mktemp)
  http_download "${tmp}" "$1" "$2" || return 1
  body=$(cat "$tmp")
  rm -f "${tmp}"
  echo "$body"
}

github_release() {
  owner_repo=$1
  version=$2
  test -z "$version" && version="latest"
  giturl="https://github.com/${owner_repo}/releases/${version}"
  json=$(http_copy "$giturl" "Accept:application/json")
  test -z "$json" && return 1
  version=$(echo "$json" | tr -s '\n' ' ' | sed 's/.*"tag_name":"//' | sed 's/".*//')
  test -z "$version" && return 1
  echo "$version"
}

cat /dev/null <<EOF
------------------------------------------------------------------------
End of functions from https://github.com/client9/shlib
------------------------------------------------------------------------
EOF

OWNER=ovh
REPO="ovhcloud-cli"
BINARY=ovhcloud
FORMAT=tar.gz
OS=$(uname_os)
ARCH=$(uname -m)
# release archives name 64-bit ARM "arm64", while Linux reports "aarch64"
case "$ARCH" in
	aarch64) ARCH=arm64 ;;
esac
PREFIX="$OWNER/$REPO"

# use in logging routines
log_prefix() {
	echo "$PREFIX"
}

GITHUB_DOWNLOAD=https://github.com/${OWNER}/${REPO}/releases/download

uname_os_check "$OS"

parse_args "$@"

tag_to_version

adjust_format

log_info "found version: ${VERSION} for ${TAG}/${OS}/${ARCH}"

NAME=${REPO}_${OS}_${ARCH}
TARBALL=${NAME}.${FORMAT}
TARBALL_URL=${GITHUB_DOWNLOAD}/${TAG}/${TARBALL}
CHECKSUMS=${REPO}_${VERSION}_checksums.txt

execute
