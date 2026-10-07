import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdtempSync, mkdirSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import {
  packages,
  verifyCandidate,
  validateNext,
  verifyReservedTag,
  assessArtifacts,
  publishCoupled,
  publishVerifiedArtifact,
} from './verify-release-candidate.mjs';

function fixture() {
  const root = mkdtempSync(join(tmpdir(), 'contactus-candidate-'));
  const cwd = join(root, 'frontend');
  const git = (...args) =>
    execFileSync('git', args, {
      cwd: root,
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'pipe'],
    }).trim();
  mkdirSync(cwd);
  git('init', '--initial-branch=main');
  git('config', 'user.name', 'Release fixture');
  git('config', 'user.email', 'fixture@example.invalid');
  for (const p of packages) {
    mkdirSync(join(cwd, p.root), { recursive: true });
    writeFileSync(
      join(cwd, p.root, 'package.json'),
      JSON.stringify({ name: p.name, version: '0.14.13' }),
    );
  }
  writeFileSync(join(cwd, 'CHANGELOG.md'), '## 0.14.18\n');
  git('add', '.');
  git('commit', '-m', 'chore: baseline');
  const candidate = (version = '0.14.20') => {
    for (const p of packages)
      writeFileSync(
        join(cwd, p.root, 'package.json'),
        JSON.stringify({ name: p.name, version }),
      );
    writeFileSync(join(cwd, 'CHANGELOG.md'), `## ${version}\n`);
    git('add', '.');
  };
  return { root, cwd, git, candidate };
}

test('fixed source versions and changelog are verified staged and on merged main', () => {
  const f = fixture();
  f.candidate();
  assert.equal(verifyCandidate('cached', f.cwd), '0.14.20');
  f.git('switch', '-c', 'release');
  f.git('commit', '-m', 'chore(release): prepare');
  f.git('switch', 'main');
  f.git('merge', '--no-ff', 'release', '-m', 'chore(release): merge');
  assert.equal(verifyCandidate('committed', f.cwd), '0.14.20');
});

test('ordinary source change never becomes a release or prepares a release loop', () => {
  const f = fixture();
  writeFileSync(join(f.cwd, 'query.ts'), 'export const query = 1;');
  f.git('add', '.');
  f.git('commit', '-m', 'feat: source');
  assert.equal(verifyCandidate('committed', f.cwd), null);
});

test('rejects non-release files in or outside frontend, missing paired manifest and wrong identity', () => {
  for (const location of ['frontend/query.ts', 'backend/go.mod']) {
    const f = fixture();
    f.candidate();
    mkdirSync(join(f.root, location.split('/')[0]), { recursive: true });
    writeFileSync(join(f.root, location), 'unexpected');
    f.git('add', '.');
    assert.throws(() => verifyCandidate('cached', f.cwd), /non-release/);
  }
  const missing = fixture();
  missing.candidate();
  missing.git(
    'restore',
    '--staged',
    'frontend/libs/extensions/contactus/ui/package.json',
  );
  assert.throws(() => verifyCandidate('cached', missing.cwd), /Both fixed/);
  const identity = fixture();
  identity.candidate();
  writeFileSync(
    join(identity.cwd, packages[0].root, 'package.json'),
    JSON.stringify({ name: '@other/package', version: '0.14.20' }),
  );
  identity.git('add', '.');
  assert.throws(() => verifyCandidate('cached', identity.cwd), /identity/);
});

test('rejects mismatched fixed versions and changelog', () => {
  const f = fixture();
  f.candidate();
  writeFileSync(
    join(f.cwd, packages[1].root, 'package.json'),
    JSON.stringify({ name: packages[1].name, version: '0.14.21' }),
  );
  f.git('add', '.');
  assert.throws(() => verifyCandidate('cached', f.cwd), /disagree/);
  f.candidate();
  writeFileSync(join(f.cwd, 'CHANGELOG.md'), '## 0.14.21\n');
  f.git('add', '.');
  assert.throws(() => verifyCandidate('cached', f.cwd), /Changelog/);
});

test('explicit next version advances published/tagged19 despite source13 and changelog18', () => {
  for (const version of ['0.14.13', '0.14.18', '0.14.19', 'patch', '01.14.20'])
    assert.throws(() => validateNext(version, ['0.14.19']));
  assert.doesNotThrow(() => validateNext('0.14.20', ['0.14.13', '0.14.19']));
  assert.throws(() => validateNext('0.14.20', ['0.14.21']), /advance/);
});

test('reserved tag is annotated and bound to exact checked SHA; tag-only retries retain identity', () => {
  const sha = 'a'.repeat(40),
    tag = `${'b'.repeat(40)}\trefs/tags/v0.14.20\n${sha}\trefs/tags/v0.14.20^{}`;
  assert.doesNotThrow(() => verifyReservedTag(tag, sha, '0.14.20', true));
  assert.doesNotThrow(() => verifyReservedTag('', sha, '0.14.20', false));
  assert.throws(
    () => verifyReservedTag('', sha, '0.14.20', true),
    /must be reserved/,
  );
  assert.throws(
    () => verifyReservedTag(`${sha}\trefs/tags/v0.14.20`, sha, '0.14.20', true),
    /conflicts/,
  );
  assert.throws(
    () => verifyReservedTag(tag, 'c'.repeat(40), '0.14.20', true),
    /conflicts/,
  );
  assert.throws(
    () => verifyReservedTag(tag, sha, '0.14.19', true),
    /conflicts/,
  );
  assert.throws(
    () => verifyReservedTag(tag, 'unbound', '0.14.20', true),
    /Invalid/,
  );
});

function publicationFixture() {
  const version = '0.14.20';
  const artifacts = packages.map((p, i) => ({
    ...p,
    version,
    integrity: `sha512-fixture${i}`,
  }));
  const state = Object.fromEntries(
    packages.map((p) => [
      p.name,
      { integrity: null, tags: { latest: '0.14.19' } },
    ]),
  );
  const calls = [],
    receipts = [];
  const options = {
    version,
    artifacts,
    readState: () => structuredClone(state),
    publishMissing: (projects, tag) => {
      calls.push({ projects, tag });
      for (const project of projects) {
        const artifact = artifacts.find((p) => p.project === project);
        state[artifact.name].integrity = artifact.integrity;
        state[artifact.name].tags[tag] = version;
      }
    },
    addTag: (name, target, tag) => {
      calls.push({ name, target, tag });
      state[name].tags[tag] = target;
    },
    save: (receipt) => receipts.push(receipt),
  };
  return { version, artifacts, state, calls, receipts, options };
}

test('both packages stage before any latest promotion; identical completed retry performs no writes', () => {
  const f = publicationFixture();
  publishCoupled(f.options);
  assert.deepEqual(f.calls[0], {
    projects: packages.map((p) => p.project),
    tag: 'candidate-v0.14.20',
  });
  assert.equal(
    f.receipts.find((r) => r.phase === 'staged').state[packages[1].name].tags
      .latest,
    '0.14.19',
  );
  assert.equal(f.receipts.at(-1).phase, 'promoted');
  f.calls.length = 0;
  publishCoupled(f.options);
  assert.equal(f.calls.length, 0);
});

test('partial upload failure leaves latest unchanged and retry only publishes missing identical counterpart', () => {
  const f = publicationFixture();
  f.options.publishMissing = (projects, tag) => {
    const a = f.artifacts[0];
    f.state[a.name].integrity = a.integrity;
    f.state[a.name].tags[tag] = f.version;
    throw Error('second upload failed');
  };
  assert.throws(() => publishCoupled(f.options), /upload failed/);
  assert.ok(packages.every((p) => f.state[p.name].tags.latest === '0.14.19'));
  f.options.publishMissing = (projects, tag) => {
    assert.deepEqual(projects, [packages[1].project]);
    const a = f.artifacts[1];
    f.state[a.name].integrity = a.integrity;
    f.state[a.name].tags[tag] = f.version;
  };
  publishCoupled(f.options);
  assert.ok(packages.every((p) => f.state[p.name].tags.latest === f.version));
});

test('partial latest promotion retries only after BOTH artifact and tag revalidation', () => {
  const f = publicationFixture();
  const add = f.options.addTag;
  f.options.addTag = (name, target, tag) => {
    if (name === packages[1].name && tag === 'latest')
      throw Error('second promotion failed');
    add(name, target, tag);
  };
  assert.throws(() => publishCoupled(f.options), /second promotion/);
  assert.equal(f.state[packages[0].name].tags.latest, f.version);
  assert.equal(f.state[packages[1].name].tags.latest, '0.14.19');
  f.options.addTag = add;
  f.calls.length = 0;
  const pristine = structuredClone(f.state);
  f.state[packages[0].name].integrity = 'sha512-wrong';
  assert.throws(() => publishCoupled(f.options), /differs/);
  assert.equal(f.calls.length, 0);
  Object.assign(f.state, structuredClone(pristine));
  f.state[packages[0].name].tags['candidate-v0.14.20'] = '0.14.18';
  assert.throws(() => publishCoupled(f.options), /conflicts/);
  assert.equal(f.calls.length, 0);
  Object.assign(f.state, structuredClone(pristine));
  publishCoupled(f.options);
  assert.deepEqual(f.calls, [
    { name: packages[1].name, target: f.version, tag: 'latest' },
  ]);
});

test('existing candidate tag conflict, uncertain artifact, and newer latest all fail before writes', () => {
  for (const mutate of [
    (f) => {
      f.state[packages[0].name].tags['candidate-v0.14.20'] = '0.14.18';
    },
    (f) => {
      f.state[packages[1].name].integrity = 'sha512-other';
    },
    (f) => {
      f.state[packages[1].name].tags.latest = '0.14.21';
    },
    (f) => {
      f.state[packages[1].name].tags.latest = 'unparseable';
    },
    (f) => {
      f.options.readState = () => {
        throw Error('registry unavailable');
      };
    },
  ]) {
    const f = publicationFixture();
    mutate(f);
    assert.throws(() => publishCoupled(f.options));
    assert.equal(f.calls.length, 0);
  }
});

test('artifact identity is exact for both fixed projects', () => {
  const f = publicationFixture();
  f.artifacts[1].name = f.artifacts[0].name;
  assert.throws(
    () => assessArtifacts(f.version, f.artifacts, f.state),
    /identity/,
  );
});

test('publisher uses only the preverified controlled tarball bytes and fixed registry/tag', () => {
  for (const p of packages) {
    const directory = mkdtempSync(join(tmpdir(), 'contactus-upload-'));
    const version = '0.14.20';
    const file = join(
      directory,
      `${p.name.replace('@', '').replace('/', '-')}-${version}.tgz`,
    );
    const bytes = Buffer.from('verified package tarball fixture');
    writeFileSync(file, bytes);
    const artifact = {
      ...p,
      version,
      directory,
      file,
      integrity: `sha512-${createHash('sha512').update(bytes).digest('base64')}`,
    };
    const writes = [];
    const publish = (args) => writes.push(args);
    publishVerifiedArtifact(artifact, 'candidate-v0.14.20', publish);
    assert.deepEqual(writes, [
      [
        'publish',
        file,
        '--tag',
        'candidate-v0.14.20',
        '--access',
        'public',
        '--registry',
        'https://registry.npmjs.org',
      ],
    ]);
    writes.length = 0;
    assert.throws(
      () => publishVerifiedArtifact(artifact, 'latest', publish),
      /identity/,
    );
    assert.throws(
      () =>
        publishVerifiedArtifact(
          { ...artifact, file: join(directory, 'other.tgz') },
          'candidate-v0.14.20',
          publish,
        ),
      /controlled/,
    );
    writeFileSync(file, 'changed package bytes');
    assert.throws(
      () => publishVerifiedArtifact(artifact, 'candidate-v0.14.20', publish),
      /bytes changed/,
    );
    assert.equal(writes.length, 0);
  }
});
