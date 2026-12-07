import { spawnSync } from 'node:child_process';
import { mkdtempSync, readdirSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { build } from 'esbuild';

const __dirname = fileURLToPath(new URL('.', import.meta.url));
const frontendRoot = resolve(__dirname, '..');
const testsDir = resolve(frontendRoot, 'src/lib/__tests__');

const testFiles = readdirSync(testsDir)
  .filter((name) => name.endsWith('.test.ts'))
  .sort()
  .map((name) => join(testsDir, name));

if (testFiles.length === 0) {
  console.error('No test files found in', testsDir);
  process.exit(1);
}

const tempDir = mkdtempSync(join(tmpdir(), 'lmm-frontend-tests-'));

try {
  await build({
    entryPoints: testFiles,
    outdir: tempDir,
    bundle: true,
    platform: 'node',
    format: 'esm',
    target: 'node20',
    outExtension: { '.js': '.mjs' },
    external: ['node:*'],
    sourcemap: 'inline',
  });

  const bundledFiles = readdirSync(tempDir)
    .filter((name) => name.endsWith('.mjs'))
    .sort()
    .map((name) => join(tempDir, name));

  const result = spawnSync(process.execPath, ['--test', ...bundledFiles], {
    stdio: 'inherit',
  });

  process.exitCode = result.status ?? 1;
} finally {
  rmSync(tempDir, { recursive: true, force: true });
}
