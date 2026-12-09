#!/usr/bin/env bash
#
# check_roadmap_test.sh
# Accepted and rejected cases for check_roadmap.sh (run by `make scripts-check`), as
# docs/DOCUMENTATION.md requires for every checker.
set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/check_roadmap.sh"
work="$(mktemp -d)"
trap 'rm -rf -- "${work}"' EXIT

header='# Roadmap

Tracked version: **v1.2.3**.

## Next action

Next: GLD-002.
'

write_case() {
    local roadmap_tasks="$1" archive_tasks="$2"
    printf '%s\n## Work\n\n%s\n' "${header}" "${roadmap_tasks}" >"${work}/ROADMAP.md"
    printf '# Archive\n\n## Work\n\n%s\n' "${archive_tasks}" >"${work}/ROADMAP_ARCHIVE.md"
}

expect() {
    local want="$1" name="$2" version="${3:-1.2.3}"
    local got
    if bash "${script}" "${version}" "${work}/ROADMAP.md" "${work}/ROADMAP_ARCHIVE.md" >/dev/null 2>&1; then got=pass; else got=fail; fi
    if [[ "${got}" != "${want}" ]]; then
        echo "roadmap-test: ${name}: got ${got}, want ${want}" >&2
        exit 1
    fi
}

write_case '- [ ] **GLD-002 — Todo**: later.
- [~] **GLD-003 — Doing**: now.' '- [x] **GLD-001 — Done**: shipped.
- [-] **GLD-004 — Dropped**: superseded by GLD-003.'
expect pass "open tasks in the roadmap, closed ones in the archive"
expect fail "tracked version differs" "1.2.4"

write_case '- [x] **GLD-001 — Done**: shipped.' ''
expect fail "done task left in the roadmap"

write_case '- [-] **GLD-004 — Dropped**: superseded.' ''
expect fail "dropped task left in the roadmap"

write_case '- [ ] **GLD-002 — Todo**: later.' '- [~] **GLD-003 — Doing**: now.'
expect fail "open task in the archive"

write_case '- [ ] **GLD-002 — Todo**: later.' '- [x] **GLD-002 — Done**: shipped.'
expect fail "same ID in both pages"

write_case '' ''
expect fail "no task at all"

printf '# Roadmap\n\nTracked version: **v1.2.3**.\n\n- [ ] **GLD-002 — Todo**: later.\n' >"${work}/ROADMAP.md"
expect fail "missing next-action section"

echo "roadmap-test: OK"
