#!/usr/bin/env bash
#
# check_roadmap.sh
# Structure of the roadmap and its archive (docs/DOCUMENTATION.md, "Roadmap, changelog
# and version traceability"):
#   - docs/ROADMAP.md tracks the current version and has a "## Next action" section;
#   - every GLD-NNN task ID is unique across the roadmap and its archive;
#   - the roadmap keeps only open tasks ([ ] to do, [~] in progress) and the archive only
#     closed ones ([x] done, [-] dropped), so the roadmap opens on the work ahead.
# Usage: check_roadmap.sh <version> [roadmap] [archive]
set -euo pipefail

version="${1:?usage: check_roadmap.sh <version> [roadmap] [archive]}"
roadmap="${2:-docs/ROADMAP.md}"
archive="${3:-docs/ROADMAP_ARCHIVE.md}"

fail() {
    local message="$1"
    echo "roadmap-check: ${message}" >&2
    exit 1
}

for file in "${roadmap}" "${archive}"; do
    [[ -f "${file}" ]] || fail "file not found: ${file}"
done

grep -qF "Tracked version: **v${version}**." "${roadmap}" || fail "tracked version does not match v${version}"
grep -q '^## Next action$' "${roadmap}" || fail "missing next-action section"

task_pattern='^- \[[ x~-]\] \*\*GLD-[0-9]{3}'
ids="$(cat "${roadmap}" "${archive}" | grep -oE "${task_pattern}" | grep -oE 'GLD-[0-9]{3}' || true)"
[[ -n "${ids}" ]] || fail "no task IDs found"
duplicates="$(printf '%s\n' "${ids}" | sort | uniq -d)"
[[ -z "${duplicates}" ]] || fail "duplicate task IDs: ${duplicates//$'\n'/ }"

closed="$(grep -oE '^- \[[x-]\] \*\*GLD-[0-9]{3}' "${roadmap}" | grep -oE 'GLD-[0-9]{3}' || true)"
[[ -z "${closed}" ]] || fail "closed tasks belong in ${archive}: ${closed//$'\n'/ }"
open_tasks="$(grep -oE '^- \[[ ~]\] \*\*GLD-[0-9]{3}' "${archive}" | grep -oE 'GLD-[0-9]{3}' || true)"
[[ -z "${open_tasks}" ]] || fail "open tasks belong in ${roadmap}: ${open_tasks//$'\n'/ }"

echo "roadmap-check: OK"
