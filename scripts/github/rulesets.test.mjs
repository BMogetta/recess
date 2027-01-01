// Runs scripts/github/rulesets.sh against a fake `gh` to test how it
// compares the ruleset files with the live rulesets: GitHub's own fields and
// the order of rules and bypass actors never count as a difference, any
// other field does. The script and lib.sh are copied next to fixture ruleset
// files, so the committed rulesets do not matter here. Needs bash and jq.
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { chmodSync, copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { fileURLToPath } from 'node:url'

const here = fileURLToPath(new URL('.', import.meta.url))
const work = mkdtempSync(join(tmpdir(), 'rulesets-'))
after(() => rmSync(work, { recursive: true, force: true }))

const scriptDir = join(work, 'github')
mkdirSync(join(scriptDir, 'rulesets'), { recursive: true })
for (const f of ['rulesets.sh', 'lib.sh']) copyFileSync(join(here, f), join(scriptDir, f))

const protection = {
  name: 'main protection',
  target: 'branch',
  enforcement: 'active',
  conditions: { ref_name: { exclude: [], include: ['~DEFAULT_BRANCH'] } },
  bypass_actors: [
    { actor_id: 5, actor_type: 'RepositoryRole', bypass_mode: 'always' },
    { actor_id: 9, actor_type: 'Integration', bypass_mode: 'pull_request' },
  ],
  rules: [
    { type: 'deletion' },
    { type: 'non_fast_forward' },
    { type: 'required_status_checks', parameters: { required_status_checks: [{ context: 'CI Success' }], strict_required_status_checks_policy: true } },
  ],
}
const tags = {
  name: 'release tags',
  target: 'tag',
  enforcement: 'active',
  conditions: { ref_name: { exclude: [], include: ['refs/tags/*-v*'] } },
  bypass_actors: [],
  rules: [{ type: 'creation' }, { type: 'update' }],
}
writeFileSync(join(scriptDir, 'rulesets', 'main-protection.json'), JSON.stringify(protection, null, 2))
writeFileSync(join(scriptDir, 'rulesets', 'release-tags.json'), JSON.stringify(tags, null, 2))

// The fake gh serves `gh api` from the files in $FAKE_DIR: the list at
// list.json, each ruleset at <id>.json. Writes are logged with their body.
const fakeBin = join(work, 'bin')
mkdirSync(fakeBin)
writeFileSync(
  join(fakeBin, 'gh'),
  `#!/usr/bin/env bash
set -euo pipefail
[ "$1" = api ] || { echo "fake gh: only api is supported" >&2; exit 1; }
shift
method=GET filter="" path=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -X) method="$2"; shift 2 ;;
    --jq) filter="$2"; shift 2 ;;
    --input) shift 2 ;;
    *) path="$1"; shift ;;
  esac
done
if [ "$method" != GET ]; then
  { echo "$method $path"; cat; echo; } >> "$FAKE_DIR/writes.log"
  exit 0
fi
case "$path" in
  */rulesets\\?*) file="$FAKE_DIR/list.json" ;;
  */rulesets/*) file="$FAKE_DIR/\${path##*/}.json" ;;
  *) echo "fake gh: unexpected $path" >&2; exit 1 ;;
esac
if [ -n "$filter" ]; then jq -c "$filter" "$file"; else cat "$file"; fi
`,
)
chmodSync(join(fakeBin, 'gh'), 0o755)

// liveView is a ruleset as the API returns it: with GitHub's own fields and
// rules and bypass actors in another order.
function liveView(id, ruleset) {
  return {
    id,
    source_type: 'Repository',
    source: 'o/r',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-06-01T00:00:00Z',
    _links: { self: { href: `https://api.github.com/repos/o/r/rulesets/${id}` } },
    current_user_can_bypass: 'never',
    ...ruleset,
    bypass_actors: [...ruleset.bypass_actors].reverse(),
    rules: [...ruleset.rules].reverse(),
  }
}

let runs = 0

// run serves the live rulesets (a list of [id, ruleset]) and runs the script.
function run(live, ...args) {
  const dir = join(work, `live-${++runs}`)
  mkdirSync(dir)
  writeFileSync(join(dir, 'writes.log'), '')
  writeFileSync(join(dir, 'list.json'), JSON.stringify(live.map(([id, r]) => ({ id, name: r.name, target: r.target }))))
  for (const [id, r] of live) writeFileSync(join(dir, `${id}.json`), JSON.stringify(liveView(id, r)))
  const r = spawnSync('bash', [join(scriptDir, 'rulesets.sh'), '--repo', 'o/r', ...args], {
    encoding: 'utf8',
    env: { ...process.env, PATH: `${fakeBin}:${process.env.PATH}`, FAKE_DIR: dir },
  })
  assert.equal(r.status, 0, r.stdout + r.stderr)
  return { output: r.stdout, writes: readFileSync(join(dir, 'writes.log'), 'utf8') }
}

test('rulesets equal up to GitHub fields and order are left alone', () => {
  const { output, writes } = run([
    [1, protection],
    [2, tags],
  ])
  assert.match(output, /ok {6}ruleset 'main protection' \(id 1\)/)
  assert.match(output, /ok {6}ruleset 'release tags' \(id 2\)/)
  assert.match(output, /No pending changes/)
  assert.equal(writes, '')
})

test('any other difference replaces the ruleset', () => {
  const changes = [
    { ...protection, enforcement: 'evaluate' },
    { ...protection, conditions: { ref_name: { exclude: [], include: ['refs/heads/main'] } } },
    { ...protection, bypass_actors: protection.bypass_actors.slice(1) },
    { ...protection, bypass_actors: [{ ...protection.bypass_actors[0], bypass_mode: 'pull_request' }, protection.bypass_actors[1]] },
    { ...protection, rules: protection.rules.slice(1) },
    {
      ...protection,
      rules: [
        ...protection.rules.slice(0, 2),
        { type: 'required_status_checks', parameters: { required_status_checks: [{ context: 'CI Success' }], strict_required_status_checks_policy: false } },
      ],
    },
  ]
  for (const live of changes) {
    const dry = run([[1, live], [2, tags]], '--dry-run')
    assert.match(dry.output, /DRY-RUN would replace ruleset 'main protection' \(id 1\)/, JSON.stringify(live))
    assert.match(dry.output, /ok {6}ruleset 'release tags'/)
    assert.equal(dry.writes, '', 'a dry run writes nothing')
  }

  // A real run sends the file, normalized, in place of the live one.
  const { writes } = run([[1, changes[0]], [2, tags]])
  const [head, body] = writes.trim().split('\n')
  assert.equal(head, 'PUT repos/o/r/rulesets/1')
  const sent = JSON.parse(body)
  assert.equal(sent.enforcement, 'active')
  assert.deepEqual(
    sent.rules.map(r => r.type),
    ['deletion', 'non_fast_forward', 'required_status_checks'],
  )
  assert.equal(sent.id, undefined)
})

test('a missing ruleset is created and an unknown live one is only reported', () => {
  const { output, writes } = run([
    [2, tags],
    [3, { ...tags, name: 'legacy' }],
  ])
  assert.match(output, /apply {3}create ruleset 'main protection' from main-protection\.json/)
  assert.match(output, /live ruleset 'legacy' has no file in rulesets\/ \(left alone\)/)
  assert.match(writes, /^POST repos\/o\/r\/rulesets$/m)
  assert.doesNotMatch(writes, /rulesets\/3/)
})
