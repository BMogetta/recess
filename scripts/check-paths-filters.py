#!/usr/bin/env python3
"""Fail when .github/paths-filters.yml no longer covers what each Go module builds from.

CI and CD only run a service's jobs when its filter group matches the changed
files, and CI Success treats skipped jobs as passing. A shared package a service
imports but its filter does not list therefore merges without that service being
compiled, linted or tested. This check derives the real inputs from
`go list -deps -test` and compares them with the filter file.

Rules:
  - Every module in go.work has a group: services/<name> -> group <name>,
    shared -> group `shared` with 'shared/**'.
  - Each service group lists its own dir, shared/go.mod and shared/go.sum.
  - Each shared package the service (or its tests) depends on is covered by a
    'shared/<dir>/**' pattern in the group.
  - shared/testutil reads shared/db/migrations and shared/redis-keymap.md
    from disk, so a service that depends on testutil must also cover both.
  - The CI-only `go-workspace` group lists the workspace-wide build inputs.
  - The CI-only groups that gate the Paths filter coverage, Vuln and Schema
    Drift jobs keep the patterns those jobs depend on.

Usage: python3 scripts/check-paths-filters.py  (from anywhere in the repo)
"""

from __future__ import annotations

import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
FILTERS = ROOT / ".github" / "paths-filters.yml"
SHARED_MODULE = "github.com/recess/shared"

# Non-Go inputs a shared package reads at build or test time.
EXTRA_INPUTS = {
    # Migrations for the Postgres container; the keymap for the ACL users
    # that the services' redis_acl_test.go apply.
    "shared/testutil": ["shared/db/migrations", "shared/redis-keymap.md"],
}

WORKSPACE_GROUP = "go-workspace"
WORKSPACE_INPUTS = [
    "go.work",
    "go.work.sum",
    ".golangci.yml",
    ".github/workflows/ci.yml",
    ".github/paths-filters.yml",
    "scripts/check-paths-filters.py",
    "scripts/govulncheck-new.sh",
]

# CI-only groups that gate a job on their own inputs. Each must keep at least
# these patterns, or the job they gate could skip a change it has to check.
CI_ONLY_GROUPS = {
    # Any Go file or go.mod can add a shared import this check must see.
    "paths-filters-check": ["**/*.go", "**/go.mod", ".github/paths-filters.yml", "scripts/check-paths-filters.py"],
    # Any Go file can add or drop a schema a service reads.
    "release-scope": [
        "**/*.go", "shared/schemas/**", ".github/schema-consumers.json",
        ".github/workflows/pr-title.yml", "scripts/release-scope.test.mjs",
    ],
    # The Patch coverage tool job tests the tool, which parses codecov.yml.
    "patch-coverage-tool": ["scripts/patchcoverage/**", "codecov.yml", ".github/workflows/ci.yml"],
    # The MCP game tool job; its tests read the game list, rules and schemas.
    "mcp-game": [
        "tools/mcp-game/**", "docs/games/**", "shared/schemas/defs/game_id.json",
        "shared/schemas/defs/*_state.json", ".github/workflows/ci.yml",
    ],
    # The vuln matrix in ci.yml matches these exact names in the file list.
    "go-deps": [
        "**/go.mod", "**/go.sum", "go.work", "go.work.sum",
        "scripts/govulncheck-new.sh", ".github/workflows/ci.yml",
    ],
    "schema-drift": [
        "shared/schemas/**", "shared/proto/**", "frontend/src/lib/schema-generated.zod.ts",
        "frontend/package.json", "frontend/package-lock.json", "scripts/gen-schema-zod.mjs",
        "Makefile", ".github/workflows/ci.yml",
    ],
    # The Alert rules job validates these with scripts/check-alerts.sh.
    "alert-rules": [
        "infra/prometheus.yaml", "infra/prometheus-rules/**", "infra/alertmanager/**",
        "scripts/check-alerts.sh", ".github/workflows/ci.yml",
    ],
}

GROUP_RE = re.compile(r"^([A-Za-z0-9_.-]+):\s*$")
ENTRY_RE = re.compile(r"""^\s+-\s+(['"]?)(.+?)\1\s*$""")


def parse_filters(path: Path) -> dict[str, list[str]]:
    """Parse the flat `group: [patterns]` layout used by dorny/paths-filter."""
    groups: dict[str, list[str]] = {}
    current: str | None = None
    for lineno, raw in enumerate(path.read_text().splitlines(), start=1):
        # No pattern in this file contains '#', so a plain split strips comments.
        line = raw.split("#", 1)[0].rstrip()
        if not line.strip():
            continue
        if m := GROUP_RE.match(line):
            current = m.group(1)
            if current in groups:
                raise ValueError(f"{path}:{lineno}: duplicate group {current!r}")
            groups[current] = []
        elif (m := ENTRY_RE.match(line)) and current is not None:
            groups[current].append(m.group(2))
        else:
            raise ValueError(f"{path}:{lineno}: unsupported line for this checker: {raw!r}")
    return groups


def workspace_modules() -> list[str]:
    out = subprocess.run(
        ["go", "list", "-m", "-f", "{{.Dir}}"],
        cwd=ROOT, check=True, capture_output=True, text=True,
    ).stdout
    return [str(Path(d).resolve().relative_to(ROOT)) for d in out.split()]


def shared_deps(module_dir: str) -> set[str]:
    """Repo-relative dirs of the shared packages a module and its tests depend on."""
    out = subprocess.run(
        ["go", "list", "-deps", "-test", "-f", "{{.ImportPath}}", "./..."],
        cwd=ROOT / module_dir, check=True, capture_output=True, text=True,
    ).stdout
    dirs = set()
    for pkg in out.split():
        # -test adds synthetic entries like "pkg [pkg.test]" and "pkg.test".
        pkg = pkg.split(" ", 1)[0]
        if pkg == SHARED_MODULE or pkg.startswith(SHARED_MODULE + "/"):
            if pkg.endswith(".test"):
                continue
            dirs.add("shared" + pkg[len(SHARED_MODULE):])
    return dirs


def covers(patterns: list[str], path: str) -> bool:
    for p in patterns:
        if p == path or p == path + "/**":
            return True
        if p.endswith("/**") and (path + "/").startswith(p[:-2]):
            return True
    return False


def main() -> int:
    groups = parse_filters(FILTERS)
    errors: list[str] = []

    for mod in workspace_modules():
        if mod == "shared":
            if "shared/**" not in groups.get("shared", []):
                errors.append("group 'shared' must exist and list 'shared/**'")
            continue
        if not mod.startswith("services/"):
            errors.append(f"{mod}: workspace module outside services/ or shared/ is not handled by this check")
            continue
        name = mod.split("/", 1)[1]
        patterns = groups.get(name)
        if patterns is None:
            errors.append(f"{name}: no filter group for workspace module {mod}")
            continue
        for required in (f"{mod}/**", "shared/go.mod", "shared/go.sum"):
            if required not in patterns:
                errors.append(f"{name}: missing '{required}'")
        needed = set()
        for dep in shared_deps(mod):
            needed.add(dep)
            needed.update(EXTRA_INPUTS.get(dep, []))
        for dep in sorted(needed):
            if not covers(patterns, dep):
                errors.append(f"{name}: depends on {dep} but no pattern covers it (add '{dep}/**')")

    ws = groups.get(WORKSPACE_GROUP)
    if ws is None:
        errors.append(f"group '{WORKSPACE_GROUP}' is missing")
    else:
        for required in WORKSPACE_INPUTS:
            if required not in ws:
                errors.append(f"{WORKSPACE_GROUP}: missing '{required}'")

    for group, required_patterns in CI_ONLY_GROUPS.items():
        patterns = groups.get(group)
        if patterns is None:
            errors.append(f"group '{group}' is missing")
            continue
        for required in required_patterns:
            if required not in patterns:
                errors.append(f"{group}: missing '{required}'")

    if errors:
        print(f"{FILTERS.relative_to(ROOT)} is out of date:", file=sys.stderr)
        for e in errors:
            print(f"  - {e}", file=sys.stderr)
        return 1
    print(f"{FILTERS.relative_to(ROOT)} covers every workspace module's shared inputs.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
