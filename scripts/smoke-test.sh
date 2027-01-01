#!/usr/bin/env bash
# Runs an image and tests its answers, its refusal of an invalid setting, and its stop.
#
# Usage: smoke-test.sh IMAGE
set -euo pipefail
image=${1:?usage: $0 IMAGE}

container=""
cleanup() { [ -z "$container" ] || docker rm --force --volumes "$container" >/dev/null; }
trap cleanup EXIT

fail() {
	echo "FAILED: $*" >&2
	[ -z "$container" ] || docker logs "$container" >&2
	exit 1
}

# start TRUSTED_PROXIES [DOCKER_ARGS...]: runs the image and sets $container and $url.
start() {
	local proxies=$1
	shift
	cleanup
	container=$(docker run --detach --read-only --cap-drop ALL --volume /data --publish 127.0.0.1::3000 \
		--env KNOCKIN_TRUSTED_PROXIES="$proxies" --env KNOCKIN_STATIC=192.0.2.0/24 "$@" "$image")
	url=http://$(docker port "$container" 3000/tcp)
	curl --silent --output /dev/null --retry 20 --retry-delay 1 --retry-all-errors "$url/healthz" ||
		fail "no answer from $url"
}

# expect STATUS PATH [CURL_ARGS...]
expect() {
	local want=$1 path=$2 got
	shift 2
	got=$(curl --silent --output /dev/null --write-out '%{http_code}' "$@" "$url$path")
	[ "$got" = "$want" ] || fail "$path $* answered $got, want $want"
	echo "ok: $path $* -> $got"
}

# The address of the test client in the Docker network is unknown, so trust all peers.
start 0.0.0.0/0,::/0
expect 200 /healthz
expect 200 /check --header 'X-Forwarded-For: 192.0.2.5'
expect 403 /check --header 'X-Forwarded-For: 203.0.113.7'
expect 403 /check --header 'X-Forwarded-For: 192.0.2.5, 203.0.113.7'
expect 403 /check

docker stop --time 10 "$container" >/dev/null
code=$(docker inspect --format '{{.State.ExitCode}}' "$container")
[ "$code" = 0 ] || fail "exit code $code after SIGTERM, want 0"
echo "ok: stops on SIGTERM"

# The provider does not exist: knockin must answer without it.
start 0.0.0.0/0,::/0 --env KNOCKIN_URL=https://knockin.example.org --env KNOCKIN_DOMAIN=example.org \
	--env KNOCKIN_OIDC_ISSUER=https://id.invalid --env KNOCKIN_OIDC_CLIENT_ID=knockin \
	--env KNOCKIN_OIDC_CLIENT_SECRET=secret --env KNOCKIN_OIDC_GROUP=household
expect 200 / --header 'X-Forwarded-For: 203.0.113.7' --header 'Host: knockin.example.org'
expect 404 / --header 'X-Forwarded-For: 203.0.113.7'
expect 200 /admissions --header 'X-Forwarded-For: 203.0.113.7' --header 'Host: knockin.example.org'
expect 303 /check --header 'X-Forwarded-For: 203.0.113.7' --header 'X-Forwarded-Method: GET' \
	--header 'Accept: text/html'
expect 403 /check --header 'X-Forwarded-For: 203.0.113.7' --header 'X-Forwarded-Method: GET'

start 198.51.100.1
expect 403 /check --header 'X-Forwarded-For: 192.0.2.5'

if output=$(docker run --rm --env KNOCKIN_TRUSTED_PROXIES=invalid "$image" 2>&1); then
	fail "started with an invalid setting"
fi
[[ $output == *KNOCKIN_TRUSTED_PROXIES* ]] || fail "the message does not name the setting: $output"
echo "ok: refuses an invalid setting"

if output=$(docker run --rm --read-only --env KNOCKIN_TRUSTED_PROXIES=198.51.100.1 "$image" 2>&1); then
	fail "started without a writable /data"
fi
[[ $output == *KNOCKIN_DB* ]] || fail "the message does not name the setting: $output"
echo "ok: refuses to start without a writable /data"
