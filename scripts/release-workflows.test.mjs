// Checks decisions that live inline in the release workflows: cd.yml's list
// of deployable services and the job name it finds the last build by, and
// release.yml's tag parsing, which runs here as extracted from the YAML.
import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { spawnSync } from 'node:child_process'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('../', import.meta.url))
const workflow = name => readFileSync(join(root, '.github/workflows', name), 'utf8').split('\n')
const indentOf = line => line.match(/^ */)[0].length

// block returns the lines nested under lines[at], without their indent.
function block(lines, at) {
  const indent = indentOf(lines[at + 1])
  const body = []
  for (const line of lines.slice(at + 1)) {
    if (line.trim() !== '' && indentOf(line) < indent) break
    body.push(line.slice(indent))
  }
  return body
}

// jobs maps each job id of a workflow to its lines.
function jobs(lines) {
  const at = lines.indexOf('jobs:')
  assert.ok(at >= 0, 'no jobs: key')
  const out = {}
  let current = null
  for (const line of block(lines, at)) {
    const id = line.match(/^([A-Za-z0-9_-]+):\s*$/)?.[1]
    if (id) {
      current = out[id] = []
    } else if (current) {
      current.push(line)
    }
  }
  return out
}

// jobName is a job's `name:` value, unquoted.
function jobName(lines) {
  const line = lines.find(l => /^ {2}name: /.test(l))
  assert.ok(line, 'job has no name')
  return line.replace(/^ {2}name: /, '').replace(/^"(.*)"$/, '$1')
}

// step returns the `run: |` script of the step with this name.
function stepScript(lines, name) {
  const at = lines.findIndex(l => l.trim() === `- name: ${name}`)
  assert.ok(at >= 0, `step ${name} not found`)
  const run = lines.findIndex((l, i) => i > at && l.trim() === 'run: |')
  assert.ok(run >= 0, `step ${name} has no run block`)
  return block(lines, run).join('\n')
}

const services = readdirSync(join(root, 'services'), { withFileTypes: true })
  .filter(d => d.isDirectory() && existsSync(join(root, 'services', d.name, 'Dockerfile')))
  .map(d => d.name)
  .sort()

test('there are deployable services', () => {
  assert.ok(services.includes('game-server') && services.length >= 8, services.join(','))
})

const cd = workflow('cd.yml')

test("cd.yml's service list is every service under services/", () => {
  const line = cd.find(l => l.trim().startsWith('all_services='))
  assert.ok(line, 'all_services not found in cd.yml')
  const list = JSON.parse(line.trim().replace(/^all_services='(.*)'$/, '$1'))
  assert.deepEqual([...list].sort(), services)
})

test("cd.yml's manual targets offer every service", () => {
  const at = cd.findIndex(l => l.trim() === 'options:')
  assert.ok(at >= 0, 'workflow_dispatch options not found')
  const options = block(cd, at).map(l => l.replace(/^- /, '').trim())
  for (const s of services) {
    assert.ok(options.includes(s), `target ${s} missing from the workflow_dispatch options`)
  }
})

test("cd.yml looks up its last build by the job name CI gives it", () => {
  // A called workflow's job is named "<caller job name> / <job name>".
  const caller = Object.values(jobs(workflow('ci.yml'))).find(j =>
    j.some(l => /^uses: \.\/\.github\/workflows\/cd\.yml(\s|$)/.test(l.trim())),
  )
  assert.ok(caller, 'no ci.yml job calls cd.yml')
  const changes = jobs(cd).changes
  assert.ok(changes, 'cd.yml has no changes job')
  const line = cd.find(l => l.trim().startsWith('CD_JOB:'))
  assert.ok(line, 'CD_JOB not found in cd.yml')
  const cdJob = line.trim().replace(/^CD_JOB: "(.*)"$/, '$1')
  assert.equal(cdJob, `${jobName(caller)} / ${jobName(changes)}`)
})

// --- release.yml tag parsing --------------------------------------------------

const parseTag = stepScript(workflow('release.yml'), 'Parse tag')

function parse(tag) {
  const dir = mkdtempSync(join(tmpdir(), 'parse-tag-'))
  try {
    const output = join(dir, 'output')
    const r = spawnSync('bash', ['-c', parseTag], {
      encoding: 'utf8',
      env: { PATH: process.env.PATH, GITHUB_REF_NAME: tag, GITHUB_OUTPUT: output },
    })
    assert.equal(r.status, 0, r.stderr)
    return Object.fromEntries(
      readFileSync(output, 'utf8')
        .trim()
        .split('\n')
        .map(l => l.split(/=(.*)/s).slice(0, 2)),
    )
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

test('release tags parse into component, version and floating tag', () => {
  const cases = [
    ['game-server-v1.2.3', 'game-server', '1.2.3', '1.2'],
    ['notification-service-v0.10.0', 'notification-service', '0.10.0', '0.10'],
    ['ws-gateway-v0.4.1-alpha.1', 'ws-gateway', '0.4.1-alpha.1', '0.4'],
    ['user-service-v2.0.0-rc.1+build.7', 'user-service', '2.0.0-rc.1+build.7', '2.0'],
    ['auth-service-v1.0.0+build.2', 'auth-service', '1.0.0+build.2', '1.0'],
  ]
  for (const [tag, component, version, majorMinor] of cases) {
    const got = parse(tag)
    assert.deepEqual(
      got,
      {
        component,
        version,
        major_minor: majorMinor,
        context: '.',
        dockerfile: `services/${component}/Dockerfile`,
      },
      tag,
    )
  }
})

test('frontend tags build from the frontend directory', () => {
  assert.deepEqual(parse('frontend-v0.9.0-alpha.3'), {
    component: 'frontend',
    version: '0.9.0-alpha.3',
    major_minor: '0.9',
    context: './frontend',
    dockerfile: 'frontend/Dockerfile',
  })
})

test('every deployable parses to a Dockerfile that exists', () => {
  for (const component of [...services, 'frontend']) {
    const got = parse(`${component}-v1.0.0`)
    assert.equal(got.component, component)
    assert.ok(existsSync(join(root, got.dockerfile)), `${got.dockerfile} does not exist`)
  }
})
