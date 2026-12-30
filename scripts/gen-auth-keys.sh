#!/usr/bin/env bash
# Write a local development token keypair and seed into an env file
# (default .env, which is gitignored):
#   JWT_SIGNING_KEY  Ed25519 private key, base64 PKCS#8 DER (auth-service)
#   JWT_PUBLIC_KEYS  its public key, base64 SPKI DER (every service)
#   AUTH_KEY_SEED    64 hex characters (auth-service)
#
# When all three are set they are kept; FORCE=1 replaces them (every session
# signed with the old key must refresh). When only some are set the script
# stops: a keypair cannot be completed from half of it. Values are never
# printed. For deployed environments generate keys the same way but store
# them as secrets: see docs/security.md.
#
# Needs OpenSSL 1.1.1 or newer (Ed25519). OPENSSL overrides the binary; on
# macOS a Homebrew openssl@3 is used when present, since the system LibreSSL
# may lack Ed25519.
#
# Usage: scripts/gen-auth-keys.sh [env-file]
set -euo pipefail

env_file=${1:-.env}
vars="JWT_SIGNING_KEY JWT_PUBLIC_KEYS AUTH_KEY_SEED"

if [ -z "${OPENSSL:-}" ]; then
  OPENSSL=openssl
  if command -v brew >/dev/null 2>&1; then
    brew_openssl="$(brew --prefix openssl@3 2>/dev/null || true)/bin/openssl"
    if [ -x "$brew_openssl" ]; then
      OPENSSL=$brew_openssl
    fi
  fi
fi

if ! "$OPENSSL" genpkey -algorithm ed25519 >/dev/null 2>&1; then
  echo "error: $OPENSSL cannot generate Ed25519 keys; install OpenSSL 3 (macOS: brew install openssl@3) or set OPENSSL" >&2
  exit 1
fi

touch "$env_file"
chmod 600 "$env_file"

if [ "${FORCE:-}" != "1" ]; then
  set_vars="" missing=""
  for v in $vars; do
    if grep -Eq "^(export[[:space:]]+)?${v}=.+" "$env_file"; then
      set_vars="$set_vars $v"
    else
      missing="$missing $v"
    fi
  done
  if [ -z "$missing" ]; then
    echo "$env_file already has the token keys; keeping them (FORCE=1 to regenerate)"
    exit 0
  fi
  if [ -n "$set_vars" ]; then
    echo "error: $env_file sets$set_vars but not$missing; FORCE=1 replaces all three" >&2
    exit 1
  fi
fi

# Key material stays in shell variables: no key file is written.
signing_pem=$("$OPENSSL" genpkey -algorithm ed25519)
signing_key=$(printf '%s\n' "$signing_pem" | "$OPENSSL" pkey -outform DER | "$OPENSSL" base64 -A)
public_key=$(printf '%s\n' "$signing_pem" | "$OPENSSL" pkey -pubout -outform DER | "$OPENSSL" base64 -A)
seed=$("$OPENSSL" rand -hex 32)
unset signing_pem

tmp=$(mktemp "${env_file}.XXXXXX")
trap 'rm -f "$tmp"' EXIT
chmod 600 "$tmp"
grep -Ev "^(export[[:space:]]+)?(JWT_SIGNING_KEY|JWT_PUBLIC_KEYS|AUTH_KEY_SEED|JWT_SECRET)=" "$env_file" >"$tmp" || true
{
  echo "JWT_SIGNING_KEY=$signing_key"
  echo "JWT_PUBLIC_KEYS=$public_key"
  echo "AUTH_KEY_SEED=$seed"
} >>"$tmp"
# Write through the existing file so a symlinked env file stays a symlink.
cat "$tmp" >"$env_file"

echo "wrote JWT_SIGNING_KEY, JWT_PUBLIC_KEYS and AUTH_KEY_SEED to $env_file"
