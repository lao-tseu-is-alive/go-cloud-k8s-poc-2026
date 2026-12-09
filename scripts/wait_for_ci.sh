#!/usr/bin/env bash
#
# wait_for_ci.sh <commit-sha> [timeout-minutes]
# Wait for the CI workflow (ci.yml) run on a commit and fail unless it succeeded
# (GLD-103). The release and docker-publish workflows call it just before they
# publish: CI is the only workflow that runs the PostGIS and Garage integration
# tests, so nothing is published from a commit CI did not pass. `make release`
# pushes main and the tag atomically, so the commit always has a CI run.
# Needs the GitHub CLI with GH_TOKEN (actions: read) and GH_REPO.
set -euo pipefail

if [[ $# -lt 1 || $# -gt 2 ]]; then
    echo "usage: $0 <commit-sha> [timeout-minutes]" >&2
    exit 2
fi
commit="$1"
timeout_minutes="${2:-60}"
poll_seconds=30

# ci_run prints "<status> <conclusion> <url>" of the latest CI run on the commit,
# or nothing while GitHub has not created it yet.
ci_run() {
    local sha="$1"
    gh run list --workflow ci.yml --commit "${sha}" --event push --limit 1 \
        --json status,conclusion,url --jq '.[] | "\(.status) \(.conclusion) \(.url)"'
}

deadline=$((SECONDS + timeout_minutes * 60))
while ((SECONDS < deadline)); do
    run="$(ci_run "${commit}")"
    read -r status conclusion url <<<"${run:-none none none}"
    if [[ "${status}" == "completed" ]]; then
        if [[ "${conclusion}" == "success" ]]; then
            echo "wait-for-ci: CI passed on ${commit} (${url})"
            exit 0
        fi
        echo "wait-for-ci: CI ended with '${conclusion}' on ${commit} (${url}): nothing is published" >&2
        exit 1
    fi
    echo "wait-for-ci: CI on ${commit} is '${status}', checking again in ${poll_seconds}s"
    sleep "${poll_seconds}"
done
echo "wait-for-ci: no successful CI run on ${commit} after ${timeout_minutes} minutes" >&2
exit 1
