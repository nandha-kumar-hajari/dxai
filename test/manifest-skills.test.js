import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'fs-extra';
import path from 'path';
import os from 'os';
import { recordProjectSkills, readManifest, manifestSkillDirs, PROJECT_MANIFEST_PATH } from '../src/manifest.js';

let tmp;
beforeEach(() => { tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'dxai-msk-')); });
afterEach(() => { if (tmp) fs.removeSync(tmp); });

test('recordSkills accumulates every directory dxai created for a skill, mirrors included', () => {
  const a = path.join(tmp, 'a', '.agents', 'skills', 'frontend-design');
  const mirrorA = path.join(tmp, 'a', '.claude', 'skills', 'frontend-design');
  recordProjectSkills({ installed: ['frontend-design'], dirs: { 'frontend-design': [a, mirrorA] } }, tmp);
  const b = path.join(tmp, 'b', '.agents', 'skills', 'frontend-design');
  recordProjectSkills({ installed: ['frontend-design'], dirs: { 'frontend-design': [b] } }, tmp);

  const m = readManifest(path.join(tmp, PROJECT_MANIFEST_PATH));
  const entry = m.skills['frontend-design'];
  assert.equal(entry.path, undefined); // no legacy base dir: it would re-add a directory dxai did not create
  assert.deepEqual(new Set(entry.dirs), new Set([a, mirrorA, b]));
  assert.deepEqual(new Set(manifestSkillDirs(entry, 'frontend-design')), new Set(entry.dirs));
});

test('recordSkills records nothing for a skill whose directories all pre-existed', () => {
  recordProjectSkills({ installed: [], skipped: ['frontend-design'], dirs: {} }, tmp);
  assert.ok(!fs.existsSync(path.join(tmp, PROJECT_MANIFEST_PATH)));
});

test('manifestSkillDirs understands the legacy { path } shape', () => {
  assert.deepEqual(manifestSkillDirs({ path: '/p/.agents/skills' }, 'docx'), [path.join('/p/.agents/skills', 'docx')]);
  assert.deepEqual(manifestSkillDirs(undefined, 'docx'), []);
});
