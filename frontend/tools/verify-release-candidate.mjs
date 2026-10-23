#!/usr/bin/env node

import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { lstatSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

export const packages = [
  {
    project: 'ext-contactus-runtime',
    name: '@sneat/extension-contactus',
    root: 'libs/extensions/contactus/runtime',
  },
  {
    project: 'ext-contactus-ui',
    name: '@sneat/extension-contactus-ui',
    root: 'libs/extensions/contactus/ui',
  },
];
const registry = 'https://registry.npmjs.org';
const semver = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/;

export function compareVersions(left, right) {
  if (!semver.test(left) || !semver.test(right))
    throw Error('Expected stable SemVer');
  const a = left.split('.').map(Number),
    b = right.split('.').map(Number);
  return a[0] - b[0] || a[1] - b[1] || a[2] - b[2];
}

export function validateNext(version, versions) {
  if (!semver.test(version))
    throw Error('An explicit stable release version is required');
  for (const previous of versions) {
    if (semver.test(previous) && compareVersions(version, previous) <= 0) {
      throw Error(
        `Release ${version} must advance already published/tagged ${previous}`,
      );
    }
  }
}

export function verifyReservedTag(remote, sha, version, required) {
  if (!/^[0-9a-f]{40}$/.test(sha) || !semver.test(version))
    throw Error('Invalid checked release identity');
  if (!remote.trim()) {
    if (required)
      throw Error(
        'Checked source version tag must be reserved before npm writes',
      );
    return;
  }
  const rows = remote.trim().split('\n');
  if (
    rows.length !== 2 ||
    !rows.some(
      (row) =>
        /^[0-9a-f]{40}\t/.test(row) && row.endsWith(`\trefs/tags/v${version}`),
    ) ||
    !rows.includes(`${sha}\trefs/tags/v${version}^{}`)
  )
    throw Error('Existing release tag conflicts with checked source');
}

export function verifyCandidate(mode, cwd = process.cwd()) {
  if (!['cached', 'committed'].includes(mode))
    throw Error('Choose cached or committed');
  const git = (...args) =>
    execFileSync('git', args, { cwd, encoding: 'utf8' }).trim();
  const prefix = git('rev-parse', '--show-prefix');
  const baseline = mode === 'cached' ? 'HEAD' : 'HEAD^1';
  const diff = mode === 'cached' ? ['--cached', baseline] : [baseline, 'HEAD'];
  const changed = git('diff', '--name-only', '--diff-filter=ACDMRT', ...diff)
    .split('\n')
    .filter(Boolean);
  if (!changed.includes(`${prefix}CHANGELOG.md`)) return null;
  const manifests = packages.map((p) => `${prefix}${p.root}/package.json`);
  const allowed = new Set([
    ...manifests,
    `${prefix}CHANGELOG.md`,
    `${prefix}pnpm-lock.yaml`,
  ]);
  if (changed.some((path) => !allowed.has(path)))
    throw Error('Release candidate contains non-release changes');
  if (manifests.some((path) => !changed.includes(path)))
    throw Error('Both fixed package manifests must advance');
  const read = (path) =>
    git(
      'show',
      mode === 'cached' ? `:${prefix}${path}` : `HEAD:${prefix}${path}`,
    );
  let version;
  for (const p of packages) {
    const after = JSON.parse(read(`${p.root}/package.json`));
    const before = JSON.parse(
      git('show', `${baseline}:${prefix}${p.root}/package.json`),
    );
    if (
      after.name !== p.name ||
      compareVersions(after.version, before.version) <= 0
    )
      throw Error('Package identity/version did not advance');
    if (version && after.version !== version)
      throw Error('Fixed package versions disagree');
    version = after.version;
  }
  const heading = read('CHANGELOG.md').match(
    /^##\s+((?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*))(?:\s|$)/m,
  )?.[1];
  if (heading !== version)
    throw Error('Changelog and fixed package versions disagree');
  return version;
}

export function publishVerifiedArtifact(
  artifact,
  tag,
  publish = (args) => execFileSync('npm', args, { stdio: 'inherit' }),
) {
  const p = packages.find(
    (p) => p.project === artifact.project && p.name === artifact.name,
  );
  if (
    !p ||
    !semver.test(artifact.version) ||
    tag !== `candidate-v${artifact.version}`
  )
    throw Error('Invalid publication identity/tag');
  const filename = `${p.name.replace('@', '').replace('/', '-')}-${artifact.version}.tgz`;
  if (
    resolve(artifact.file) !== join(artifact.directory, filename) ||
    !lstatSync(artifact.file).isFile() ||
    lstatSync(artifact.file).isSymbolicLink()
  )
    throw Error('Invalid controlled artifact file');
  const integrity = `sha512-${createHash('sha512').update(readFileSync(artifact.file)).digest('base64')}`;
  if (integrity !== artifact.integrity)
    throw Error('Artifact bytes changed before publication');
  publish([
    'publish',
    artifact.file,
    '--tag',
    tag,
    '--access',
    'public',
    '--registry',
    registry,
  ]);
}

export function assessArtifacts(version, artifacts, state) {
  if (!semver.test(version) || artifacts.length !== packages.length)
    throw Error('Invalid fixed release');
  const candidate = `candidate-v${version}`;
  const missing = [];
  for (const p of packages) {
    const artifact = artifacts.find((a) => a.name === p.name);
    const remote = state[p.name];
    if (
      !artifact ||
      artifact.version !== version ||
      artifact.project !== p.project ||
      !/^sha512-\S+$/.test(artifact.integrity)
    )
      throw Error('Invalid artifact identity');
    if (
      !remote ||
      !remote.tags ||
      (remote.integrity !== null && remote.integrity !== artifact.integrity)
    )
      throw Error(`Registry artifact differs for ${p.name}`);
    if (remote.tags[candidate] && remote.tags[candidate] !== version)
      throw Error(`Candidate tag conflicts for ${p.name}`);
    if (remote.tags.latest && compareVersions(remote.tags.latest, version) > 0)
      throw Error('Refusing a latest downgrade');
    if (remote.integrity === null) {
      if (remote.tags[candidate] === version || remote.tags.latest === version)
        throw Error('Registry tags reference an absent artifact');
      missing.push(p.project);
    }
  }
  return { candidate, missing };
}

// npm dist-tags are independent writes, not an atomic promotion. Every retry
// rebuilds this same checked SHA and rechecks BOTH identities and current tags.
export function publishCoupled({
  version,
  artifacts,
  readState,
  publishMissing,
  addTag,
  save,
}) {
  let state = readState();
  let assessment = assessArtifacts(version, artifacts, state);
  save({ phase: 'assessed', state });
  if (assessment.missing.length) {
    publishMissing(assessment.missing, assessment.candidate);
  }
  state = readState();
  assessment = assessArtifacts(version, artifacts, state);
  if (assessment.missing.length)
    throw Error(
      'Both staged package artifacts must be visible before promotion',
    );
  for (const p of packages) {
    // Recover an already-published identical package without republishing it.
    state = readState();
    assessArtifacts(version, artifacts, state);
    if (!state[p.name].tags[assessment.candidate])
      addTag(p.name, version, assessment.candidate);
  }
  state = readState();
  assessArtifacts(version, artifacts, state);
  if (
    packages.some((p) => state[p.name].tags[assessment.candidate] !== version)
  )
    throw Error('Staged tags are not verified');
  save({ phase: 'staged', state });
  for (const p of packages) {
    state = readState();
    const fresh = assessArtifacts(version, artifacts, state);
    if (
      fresh.missing.length ||
      packages.some((q) => state[q.name].tags[fresh.candidate] !== version)
    )
      throw Error('Staged artifacts changed before promotion');
    if (state[p.name].tags.latest !== version)
      addTag(p.name, version, 'latest');
    save({ phase: 'promoting', promoted: p.name, state: readState() });
  }
  state = readState();
  assessArtifacts(version, artifacts, state);
  if (packages.some((p) => state[p.name].tags.latest !== version))
    throw Error('Latest promotion is incomplete');
  save({ phase: 'promoted', state });
}

function npmJSON(args, absentAllowed = false) {
  try {
    return JSON.parse(
      execFileSync('npm', [...args, '--registry', registry, '--json'], {
        encoding: 'utf8',
        stdio: ['ignore', 'pipe', 'pipe'],
      }),
    );
  } catch (error) {
    // Only an explicit registry E404 means absent; transport/auth/invalid JSON
    // refuses publication instead of treating uncertainty as a new package.
    if (absentAllowed) {
      try {
        if (JSON.parse(error.stdout?.toString() || '{}').error?.code === 'E404')
          return null;
      } catch {
        /* refuse below */
      }
    }
    throw Error('Registry lookup failed or returned invalid JSON');
  }
}

function currentState(version) {
  return Object.fromEntries(
    packages.map((p) => {
      const integrity = npmJSON(
        ['view', `${p.name}@${version}`, 'dist.integrity'],
        true,
      );
      const tags = npmJSON(['view', p.name, 'dist-tags']);
      if (
        (integrity !== null && typeof integrity !== 'string') ||
        !tags ||
        Array.isArray(tags) ||
        typeof tags !== 'object' ||
        Object.values(tags).some((v) => typeof v !== 'string')
      )
        throw Error('Invalid registry evidence');
      return [p.name, { integrity, tags }];
    }),
  );
}

function packedArtifacts(version, directory) {
  return packages.map((p) => {
    const folder = resolve(`dist/${p.root}`);
    const manifest = JSON.parse(
      readFileSync(join(folder, 'package.json'), 'utf8'),
    );
    if (manifest.name !== p.name || manifest.version !== version)
      throw Error('Built package differs from checked source');
    const packed = npmJSON(['pack', folder, '--pack-destination', directory]);
    if (
      !Array.isArray(packed) ||
      packed.length !== 1 ||
      packed[0].name !== p.name ||
      packed[0].version !== version
    )
      throw Error('Invalid packed artifact');
    const integrity = `sha512-${createHash('sha512')
      .update(readFileSync(join(directory, packed[0].filename)))
      .digest('base64')}`;
    if (integrity !== packed[0].integrity)
      throw Error('Packed artifact integrity mismatch');
    const filename = `${p.name.replace('@', '').replace('/', '-')}-${version}.tgz`;
    if (packed[0].filename !== filename) throw Error('Invalid packed filename');
    return {
      ...p,
      version,
      integrity,
      directory,
      file: join(directory, filename),
    };
  });
}

function cli() {
  const [command, argument] = process.argv.slice(2);
  if (command === '--cached' || command === '--committed') {
    const version = verifyCandidate(command.slice(2));
    if (version) console.log(version);
  } else if (command === '--validate-next') {
    const rows = execFileSync(
      'git',
      ['ls-remote', '--tags', 'origin', 'refs/tags/v*'],
      { encoding: 'utf8' },
    );
    const versions = rows
      .split('\n')
      .map((row) => row.match(/\srefs\/tags\/v([^\s^]+)$/)?.[1])
      .filter(Boolean);
    for (const p of packages) {
      const published = npmJSON(['view', p.name, 'versions']);
      if (
        !Array.isArray(published) ||
        published.some((v) => typeof v !== 'string')
      )
        throw Error('Invalid published version evidence');
      versions.push(...published);
    }
    validateNext(argument, versions);
  } else if (command === '--artifact-plan' || command === '--publish') {
    if (
      !/^[0-9a-f]{40}$/.test(argument || '') ||
      execFileSync('git', ['rev-parse', 'HEAD'], {
        encoding: 'utf8',
      }).trim() !== argument
    )
      throw Error('Publication must use the exact checked SHA');
    const version = verifyCandidate('committed');
    if (!version) throw Error('Checked source is not a release candidate');
    const remoteTag = execFileSync(
      'git',
      [
        'ls-remote',
        'origin',
        `refs/tags/v${version}`,
        `refs/tags/v${version}^{}`,
      ],
      { encoding: 'utf8' },
    ).trim();
    verifyReservedTag(remoteTag, argument, version, command === '--publish');
    const directory = mkdtempSync(join(tmpdir(), 'contactus-release-'));
    const artifacts = packedArtifacts(version, directory);
    if (command === '--artifact-plan') {
      console.log(
        JSON.stringify({
          checkedSHA: argument,
          version,
          artifacts,
          ...assessArtifacts(version, artifacts, currentState(version)),
        }),
      );
      return;
    }
    const receipt = process.env.RELEASE_RECEIPT_PATH;
    if (!receipt || !process.env.NODE_AUTH_TOKEN)
      throw Error('Publication credential/receipt required');
    const save = (evidence) => {
      const record = { checkedSHA: argument, version, artifacts, ...evidence };
      writeFileSync(receipt, JSON.stringify(record, null, 2) + '\n', {
        mode: 0o600,
      });
      // This safe identity/phase record survives runner teardown in the job log.
      console.log(JSON.stringify(record));
    };
    const assertReservedSource = () =>
      verifyReservedTag(
        execFileSync(
          'git',
          [
            'ls-remote',
            'origin',
            `refs/tags/v${version}`,
            `refs/tags/v${version}^{}`,
          ],
          { encoding: 'utf8' },
        ),
        argument,
        version,
        true,
      );
    const readState = () => {
      assertReservedSource();
      return currentState(version);
    };
    publishCoupled({
      version,
      artifacts,
      readState,
      save,
      publishMissing: (projects, tag) => {
        for (const project of projects) {
          const artifact = artifacts.find((p) => p.project === project);
          const fresh = assessArtifacts(version, artifacts, readState());
          if (fresh.missing.includes(project))
            publishVerifiedArtifact(artifact, tag);
        }
      },
      addTag: (name, target, tag) => {
        assertReservedSource();
        execFileSync(
          'npm',
          ['dist-tag', 'add', `${name}@${target}`, tag, '--registry', registry],
          { stdio: 'inherit' },
        );
      },
    });
  } else throw Error('Unsupported release verification command');
}

if (
  process.argv[1] &&
  resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
  try {
    cli();
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}
