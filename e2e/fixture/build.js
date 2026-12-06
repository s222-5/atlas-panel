import { execFile } from 'node:child_process';
import { mkdtemp, rm } from 'node:fs/promises';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';

export default async function buildFixture() {
  const buildDir = await mkdtemp('/tmp/atlas-e2e-build-');
  const binary = join(buildDir, 'fixture');
  const cleanup = () => rm(buildDir, { recursive: true, force: true });
  try {
    await promisify(execFile)('go', ['build', '-o', binary, './e2e/fixture'], {
      cwd: fileURLToPath(new URL('../../', import.meta.url)),
      timeout: 180_000,
      env: { ...process.env, CGO_ENABLED: '0', GOWORK: 'off' },
    });
    process.env.ATLAS_E2E_FIXTURE = binary;
    return cleanup;
  } catch (error) {
    await cleanup();
    throw error;
  }
}
