#!/bin/sh
# One-shot setup of the local OpenBao (compose profile openbao) for
# auth-service's transit signer. Runs as root in the openbao-init container,
# with the OpenBao image's busybox tools (no jq). Idempotent: safe to run
# again against the same server.
#
# It initializes and unseals the server (one key share; the init output stays
# in the openbao_state volume), enables transit, creates the recess-jwt
# ed25519 key and the auth-service policy, and writes a token limited to that
# policy to the openbao_token volume, readable only by auth-service's user.
#
# Its only output is progress lines and, last, the key's public half in the
# SPKI form JWT_PUBLIC_KEYS takes (JWT_PUBLIC_KEY=<base64>). It never prints
# a token or an unseal key.
set -eu

export BAO_ADDR=http://openbao:8200
STATE=/openbao-state
OUT=/openbao-token
KEY=recess-jwt
# auth-service's distroless image runs as nonroot.
AUTH_UID=65532
umask 077

status() { bao status -format=json 2>/dev/null || true; }

tries=0
until status | grep -q '"initialized"'; do
	tries=$((tries + 1))
	[ "$tries" -le 60 ] || { echo "openbao-init: OpenBao did not answer" >&2; exit 1; }
	sleep 1
done

# The server uses in-memory storage, so a restarted server is empty again:
# init whenever it says so, replacing the previous init output.
if status | grep -q '"initialized": *false'; then
	bao operator init -key-shares=1 -key-threshold=1 -format=json >"$STATE/init.json"
	echo "openbao-init: initialized"
fi
if status | grep -q '"sealed": *true'; then
	unseal_key=$(awk '/"unseal_keys_b64"/ { getline; gsub(/[ ",]/, ""); print; exit }' "$STATE/init.json")
	bao operator unseal "$unseal_key" >/dev/null
	echo "openbao-init: unsealed"
fi

BAO_TOKEN=$(sed -n 's/.*"root_token": *"\([^"]*\)".*/\1/p' "$STATE/init.json")
export BAO_TOKEN

if ! bao secrets list -format=json | grep -q '"transit/"'; then
	bao secrets enable transit >/dev/null
fi
if ! bao read "transit/keys/$KEY" >/dev/null 2>&1; then
	bao write -f "transit/keys/$KEY" type=ed25519 >/dev/null
fi
# The same policy docs/security.md gives a deployed auth-service.
bao policy write auth-service - >/dev/null <<POLICY
path "transit/keys/$KEY" { capabilities = ["read"] }
path "transit/sign/$KEY" { capabilities = ["update"] }
POLICY

bao token create -policy=auth-service -no-default-policy -orphan -ttl=768h -field=token >"$OUT/token.new"
chown "$AUTH_UID:$AUTH_UID" "$OUT/token.new"
chmod 0400 "$OUT/token.new"
mv "$OUT/token.new" "$OUT/token"
echo "openbao-init: transit key $KEY ready, auth-service token written"

# The newest version's raw public key, behind the fixed Ed25519 SPKI header.
latest=$(bao read -field=latest_version "transit/keys/$KEY")
raw=$(bao read -format=json "transit/keys/$KEY" | awk -v v="\"$latest\":" '
	$1 == v { found = 1 }
	found && /"public_key"/ { sub(/.*"public_key": *"/, ""); sub(/".*/, ""); print; exit }')
[ -n "$raw" ] || { echo "openbao-init: no public key for version $latest" >&2; exit 1; }
spki=$({ printf '\060\052\060\005\006\003\053\145\160\003\041\000'; printf '%s' "$raw" | base64 -d; } | base64 | tr -d '\n')
echo "JWT_PUBLIC_KEY=$spki"
