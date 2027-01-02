#!/bin/sh
# Entrypoint of the compose redis (Valkey) service. Renders the ACL users of
# users.acl with each user's password from the environment, then starts the
# server through the image entrypoint, which drops root before exec'ing
# valkey-server. Extra arguments are passed on to valkey-server.
#
# Password variables: REDIS_PASSWORD for admin, REDIS_PASSWORD_<USER> for
# every other user that has one (the user name upper-cased, `-` as `_`, for
# example REDIS_PASSWORD_GAME_SERVER). A missing password, or one with
# whitespace, stops the container: the server would otherwise start with a
# user nobody can log in as.
set -eu

template=/usr/local/etc/valkey/users.acl
rendered=/tmp/valkey-users.acl

# A restart reruns this script in the same container, and /tmp still holds the
# file from the last start, owned by valkey. Root may not open it for writing
# there: /tmp is sticky and world-writable, and the kernel's
# fs.protected_regular (2 on most hosts) refuses O_CREAT on a file owned by
# someone else. Unlinking is allowed, so start from no file.
rm -f "$rendered"
umask 077
awk -v placeholder='>$PASSWORD' '
  /^[[:space:]]*(#|$)/ { next }
  $1 != "user" { print "users.acl: not a user line: " $1 > "/dev/stderr"; exit 1 }
  {
    var = "REDIS_PASSWORD_" toupper($2)
    gsub(/-/, "_", var)
    if ($2 == "admin") var = "REDIS_PASSWORD"
    i = index($0, placeholder)
    if (i == 0) { print; next }
    pw = ENVIRON[var]
    if (pw == "" || pw ~ /[[:space:]]/) {
      print "users.acl: " var " is empty or has whitespace (user " $2 ")" > "/dev/stderr"
      exit 1
    }
    # substr keeps the leading ">" of the placeholder; no sub(): a password
    # with & or \ would be rewritten by it.
    print substr($0, 1, i) pw substr($0, i + length(placeholder))
  }
' "$template" > "$rendered"
chown valkey:valkey "$rendered"

exec docker-entrypoint.sh valkey-server --aclfile "$rendered" "$@"
