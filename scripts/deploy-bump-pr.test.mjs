// Tests the decisions of scripts/deploy-bump-pr.sh: the SemVer comparison
// that keeps a late release from moving a pin backwards, and the skip and
// ancestor checks, run end to end against a temporary deploy repository with
// `curl` replaced by a fake GitHub API. Needs bash, git, jq and yq (all on
// the GitHub runner).
import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { fileURLToPath } from 'node:url'

const script = fileURLToPath(new URL('deploy-bump-pr.sh', import.meta.url))
const source = readFileSync(script, 'utf8')

// --- semver_lt ---------------------------------------------------------------

const semverLt = source.match(/^semver_lt\(\) \{\n[\s\S]*?\n\}$/m)?.[0]
assert.ok(semverLt, 'semver_lt not found in deploy-bump-pr.sh')

function lt(a, b) {
  const r = spawnSync('bash', ['-c', `${semverLt}\nsemver_lt "$1" "$2"`, 'semver_lt', a, b])
  assert.ok(r.status === 0 || r.status === 1, `semver_lt ${a} ${b} exited ${r.status}: ${r.stderr}`)
  return r.status === 0
}

test('semver_lt orders versions by SemVer precedence', () => {
  const cases = [
    // cores, numerically per field, with or without the v prefix
    ['1.2.3', '1.2.4', true],
    ['1.2.4', '1.2.3', false],
    ['1.2.3', '1.2.3', false],
    ['v1.9.0', 'v1.10.0', true],
    ['v1.10.0', '1.9.0', false],
    ['0.9.9', '1.0.0', true],
    // a prerelease is lower than its release, and the core decides first
    ['1.0.0-alpha.1', '1.0.0', true],
    ['1.0.0', '1.0.0-alpha.1', false],
    ['0.9.0', '0.10.0-alpha.1', true],
    ['0.10.0-alpha.1', '0.9.0', false],
    // prerelease identifiers compare numerically
    ['1.0.0-alpha.2', '1.0.0-alpha.10', true],
    ['1.0.0-alpha.10', '1.0.0-alpha.2', false],
    ['1.0.0-alpha.1', '1.0.0-alpha.1', false],
    // build metadata is ignored
    ['1.0.0+build.2', '1.0.0+build.1', false],
    ['1.0.0+build.1', '1.0.0+build.2', false],
    ['1.0.0-alpha.1+x', '1.0.0-alpha.2', true],
    ['1.0.0-alpha.2+x', '1.0.0-alpha.2', false],
  ]
  for (const [a, b, want] of cases) {
    assert.equal(lt(a, b), want, `semver_lt ${a} ${b}`)
  }
})

// --- end to end --------------------------------------------------------------

const work = mkdtempSync(join(tmpdir(), 'deploy-bump-'))
after(() => rmSync(work, { recursive: true, force: true }))

const digest = `sha256:${'a'.repeat(64)}`
const newDigest = `sha256:${'b'.repeat(64)}`

// A fake curl answering the calls the script makes as a successful run would
// see them. Every call is logged as "METHOD path".
const fakeBin = join(work, 'bin')
mkdirSync(fakeBin)
writeFileSync(
  join(fakeBin, 'curl'),
  `#!/usr/bin/env bash
out="" method=GET url=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -o) out="$2"; shift 2 ;;
    -X) method="$2"; shift 2 ;;
    -w|-H|--data) shift 2 ;;
    -*) shift ;;
    *) url="$1"; shift ;;
  esac
done
path="\${url#https://api.github.com/}"
echo "$method $path" >> "$FAKE_LOG"
case "$method $path" in
  "GET users/"*) body='{"id":42}' code=200 ;;
  "GET repos/"*"/pulls?"*) body='[]' code=200 ;;
  "POST repos/"*"/pulls") body='{"number":7}' code=201 ;;
  "GET repos/"*"/check-runs"*) body='{"total_count":1,"check_runs":[{"name":"ci","status":"completed","conclusion":"success"}]}' code=200 ;;
  "PUT repos/"*"/merge") body='{}' code=200 ;;
  "DELETE "*) body='' code=204 ;;
  *) body='{"message":"unexpected"}' code=500 ;;
esac
printf '%s' "$body" > "$out"
printf '%s' "$code"
`,
)
chmodSync(join(fakeBin, 'curl'), 0o755)

const git = (cwd, ...args) => execFileSync('git', args, { cwd, encoding: 'utf8' }).trim()
let repoCount = 0

// deployRepo creates a bare origin holding files on main and a clone to run
// the script in; returns the clone and origin paths.
function deployRepo(files) {
  const n = ++repoCount
  const origin = join(work, `origin-${n}.git`)
  const clone = join(work, `clone-${n}`)
  git(work, 'init', '--quiet', '--bare', '--initial-branch=main', origin)
  git(work, 'clone', '--quiet', origin, clone)
  for (const [path, content] of Object.entries(files)) {
    mkdirSync(join(clone, path, '..'), { recursive: true })
    writeFileSync(join(clone, path), content)
  }
  git(clone, 'add', '.')
  git(clone, '-c', 'user.name=t', '-c', 'user.email=t@t', 'commit', '--quiet', '-m', 'init')
  git(clone, 'push', '--quiet', 'origin', 'HEAD:main')
  return { clone, origin }
}

function run(cwd, args, env = {}) {
  const log = join(work, `calls-${++repoCount}.log`)
  writeFileSync(log, '')
  const r = spawnSync('bash', [script, ...args], {
    cwd,
    encoding: 'utf8',
    env: {
      ...process.env,
      PATH: `${fakeBin}:${process.env.PATH}`,
      FAKE_LOG: log,
      GH_TOKEN: 'test-token',
      DEPLOY_REPO: 'o/deploy',
      APP_SLUG: 'release-bot',
      GITHUB_RUN_ID: '1',
      ...env,
    },
  })
  return { status: r.status, output: r.stdout + r.stderr, calls: readFileSync(log, 'utf8') }
}

const serviceFile = 'infra/k8s/charts/go-service/values/game-server.yaml'
const serviceValues = tag => `image:\n  repository: ghcr.io/o/recess-game-server\n  tag: ${tag}@${digest}\n`
const fileOnBranch = (origin, branch, file) =>
  git(origin, 'show', `${branch}:${file}`)

test('a newer service release is pinned and merged', () => {
  const { clone, origin } = deployRepo({ [serviceFile]: serviceValues('v1.2.0') })
  const r = run(clone, ['service', 'game-server', 'v1.3.0-alpha.1', newDigest])
  assert.equal(r.status, 0, r.output)
  assert.match(r.output, /Merged o\/deploy#7/)
  assert.match(r.calls, /^PUT repos\/o\/deploy\/pulls\/7\/merge$/m)
  assert.match(fileOnBranch(origin, 'release-bot/game-server-v1.3.0-alpha.1', serviceFile), new RegExp(`tag: v1.3.0-alpha.1@${newDigest}`))
})

test('an older service release is skipped, not merged', () => {
  for (const [pinned, tag] of [
    ['v1.2.0', 'v1.1.9'],
    ['v1.2.0', 'v1.2.0-alpha.3'],
    ['v1.2.0-alpha.10', 'v1.2.0-alpha.2'],
  ]) {
    const { clone, origin } = deployRepo({ [serviceFile]: serviceValues(pinned) })
    const r = run(clone, ['service', 'game-server', tag, newDigest])
    assert.equal(r.status, 0, r.output)
    assert.match(r.output, new RegExp(`Deploy bump skipped::o/deploy already pins game-server to ${pinned}, newer than ${tag}`))
    assert.doesNotMatch(r.calls, /^(POST|PUT) /m, `${tag} over ${pinned} must open nothing`)
    assert.equal(git(origin, 'branch', '--list', 'release-bot/*'), '')
  }
})

test('a release equal to the pin has nothing to merge', () => {
  const { clone } = deployRepo({ [serviceFile]: `image:\n  tag: v1.2.0@${newDigest}\n` })
  const r = run(clone, ['service', 'game-server', 'v1.2.0', newDigest])
  assert.equal(r.status, 0, r.output)
  assert.match(r.output, /Nothing to merge/)
  assert.doesNotMatch(r.calls, /^(POST|PUT) /m)
})

// --- migrations: the pin only moves to a descendant --------------------------

const jobFile = 'infra/k8s/data/db-migrations/job.yaml'
const jobYaml = tag => `apiVersion: batch/v1
kind: Job
metadata:
  name: db-migrations-${tag}
spec:
  template:
    spec:
      containers:
        - name: migrate
          image: ghcr.io/o/recess-db-migrate:${tag}@${digest}
`

// A source history: base -> next on main, and side branched from base.
const sourceDir = join(work, 'source')
mkdirSync(sourceDir)
git(sourceDir, 'init', '--quiet', '--initial-branch=main')
const commit = msg => {
  git(sourceDir, '-c', 'user.name=t', '-c', 'user.email=t@t', 'commit', '--quiet', '--allow-empty', '-m', msg)
  return git(sourceDir, 'rev-parse', '--short=7', 'HEAD')
}
const base = commit('base')
const next = commit('next')
git(sourceDir, 'checkout', '--quiet', '-b', 'side', base)
const side = commit('side')

function migrate(pinned, tag) {
  const { clone, origin } = deployRepo({ [jobFile]: jobYaml(pinned) })
  const r = run(clone, ['migrations', tag, newDigest, 'ghcr.io/o/recess-db-migrate'], { SOURCE_DIR: sourceDir })
  return { r, origin }
}

test('the migrations pin moves to a descendant commit', () => {
  const { r, origin } = migrate(`sha-${base}`, `sha-${next}`)
  assert.equal(r.status, 0, r.output)
  assert.match(r.output, /Merged o\/deploy#7/)
  const job = fileOnBranch(origin, `release-bot/db-migrations-sha-${next}`, jobFile)
  assert.match(job, new RegExp(`name: db-migrations-sha-${next}`))
  assert.match(job, new RegExp(`image: ghcr.io/o/recess-db-migrate:sha-${next}@${newDigest}`))
})

test('the migrations pin never moves to a commit off its history', () => {
  // Pinned at next: side forked before it, base is behind it.
  const pinned = `sha-${next}`
  for (const tag of [`sha-${side}`, `sha-${base}`]) {
    const { r, origin } = migrate(pinned, tag)
    assert.equal(r.status, 0, r.output)
    assert.match(r.output, new RegExp(`Deploy bump skipped::o/deploy pins the migrations image to ${pinned}, which ${tag} does not descend from`))
    assert.doesNotMatch(r.calls, /^(POST|PUT) /m)
    assert.equal(git(origin, 'branch', '--list', 'release-bot/*'), '')
  }
})

test('a migrations pin that is no commit here is replaced', () => {
  const { r } = migrate('sha-0000000', `sha-${next}`)
  assert.equal(r.status, 0, r.output)
  assert.match(r.output, /sha-0000000 is not a commit of this repository; replacing it/)
  assert.match(r.output, /Merged o\/deploy#7/)
})
