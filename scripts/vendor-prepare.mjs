#!/usr/bin/env node
// Vendor preparation tool for Atlas Panel.
//
// Downloads the PINNED xterm.js and CodeMirror 6 (raw ESM) packages from the
// public npm registry into web/vendor/ and generates web/vendor/import-map.json.
//
// This is a one-time *preparation* tool, NOT a build step: the project itself
// has no build step and never downloads anything at runtime (design pack rule).
// Re-run it only when bumping the pinned versions below.
//
// Usage:  node scripts/vendor-prepare.mjs
// Needs:  node >= 18, tar (macOS/Linux), network access to registry.npmjs.org.

import { createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import {
  copyFileSync, existsSync, mkdirSync, readFileSync, readdirSync,
  rmSync, statSync, writeFileSync,
} from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import https from 'node:https';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const VENDOR_DIR = join(ROOT, 'web', 'vendor');
const TMP_DIR = join(ROOT, 'web', '.vendor-tmp');

// --- Pinned inputs -----------------------------------------------------------

// xterm.js: only the runtime files are copied (ESM + CSS + license).
const XTERM_PKGS = [
  {
    name: '@xterm/xterm', version: '6.0.0',
    files: { 'lib/xterm.mjs': 'xterm.mjs', 'css/xterm.css': 'xterm.css', 'LICENSE': 'LICENSE-xterm' },
  },
  {
    name: '@xterm/addon-fit', version: '0.11.0',
    files: { 'lib/addon-fit.mjs': 'addon-fit.mjs', 'LICENSE': 'LICENSE-addon-fit' },
  },
  {
    name: '@xterm/addon-web-links', version: '0.12.0',
    files: { 'lib/addon-web-links.mjs': 'addon-web-links.mjs', 'LICENSE': 'LICENSE-addon-web-links' },
  },
];

// CodeMirror 6 roots: the closure (dependencies) is resolved from registry
// metadata at run time and recorded in MANIFEST.json for reproducibility.
const CM_ROOTS = [
  'codemirror@6.0.2',
  '@codemirror/lang-html@6.4.12',
  '@codemirror/lang-javascript@6.2.5',
  '@codemirror/lang-css@6.3.1',
  '@codemirror/lang-json@6.0.2',
];

// Files that browsers never need; stripped to keep the repo small.
const STRIP_SUFFIXES = ['.map', '.cjs', '.cts', '.mts', '.ts', '.d.ts'];

// --- HTTP helpers ------------------------------------------------------------

function sleep(ms) {
  return new Promise((r) => setTimeout(r, ms));
}

function httpGet(url, binary = false, tries = 6) {
  return new Promise((resolvePromise, reject) => {
    const attempt = (left) => {
      const req = https.get(url, {
        headers: { accept: binary ? 'application/octet-stream' : 'application/json' },
      }, (res) => {
        if (res.statusCode >= 300 && res.statusCode < 400 && res.headers.location) {
          res.resume();
          return httpGet(res.headers.location, binary, left).then(resolvePromise, reject);
        }
        if (res.statusCode !== 200) {
          res.resume();
          if (left > 0) return sleep(500).then(() => attempt(left - 1));
          return reject(new Error(`HTTP ${res.statusCode} for ${url}`));
        }
        const chunks = [];
        res.on('data', (c) => chunks.push(c));
        res.on('end', () => {
          const buf = Buffer.concat(chunks);
          resolvePromise(binary ? buf : buf.toString('utf8'));
        });
        res.on('error', (e) => {
          if (left > 0) return sleep(500).then(() => attempt(left - 1));
          reject(e);
        });
      });
      req.on('error', (e) => {
        if (left > 0) return sleep(500).then(() => attempt(left - 1));
        reject(e);
      });
      req.setTimeout(30000, () => req.destroy(new Error(`timeout: ${url}`)));
    };
    attempt(tries);
  });
}

async function registryMeta(name, version) {
  const body = await httpGet(`https://registry.npmjs.org/${name}/${version}`);
  const json = JSON.parse(body);
  if (!json.version) throw new Error(`no version resolved for ${name}@${version}`);
  return json;
}

// --- Tarball handling --------------------------------------------------------

function sha256(buf) {
  return createHash('sha256').update(buf).digest('hex');
}

async function extractTarball(name, version) {
  const base = name.includes('/') ? name.slice(name.indexOf('/') + 1) : name;
  const url = `https://registry.npmjs.org/${name}/-/${base}-${version}.tgz`;
  const tgz = await httpGet(url, true);
  const dest = join(TMP_DIR, `${name.replace('/', '__')}-${version}`);
  rmSync(dest, { recursive: true, force: true });
  mkdirSync(dest, { recursive: true });
  const tgzPath = join(dest, 'pkg.tgz');
  writeFileSync(tgzPath, tgz);
  execFileSync('tar', ['-xzf', tgzPath, '-C', dest]);
  rmSync(tgzPath);
  return { pkgDir: join(dest, 'package'), sha256: sha256(tgz) };
}

function stripFiles(dir) {
  for (const entry of readdirSync(dir)) {
    const p = join(dir, entry);
    if (statSync(p).isDirectory()) {
      stripFiles(p);
    } else if (STRIP_SUFFIXES.some((s) => entry.endsWith(s))) {
      rmSync(p);
    }
  }
}

function copyDir(src, dest) {
  mkdirSync(dest, { recursive: true });
  for (const entry of readdirSync(src)) {
    const s = join(src, entry);
    const d = join(dest, entry);
    if (statSync(s).isDirectory()) copyDir(s, d);
    else copyFileSync(s, d);
  }
}

// --- Entry resolution (for the import map) -----------------------------------

function entryOf(pkg) {
  const ex = pkg.exports && pkg.exports['.'];
  if (typeof ex === 'string') return ex.replace(/^\.\//, '');
  if (ex && typeof ex === 'object') {
    const cond = ex.import || ex.default;
    if (typeof cond === 'string') return cond.replace(/^\.\//, '');
    if (cond && typeof cond === 'object') {
      const c = cond.import || cond.default;
      if (typeof c === 'string') return c.replace(/^\.\//, '');
    }
  }
  if (pkg.module) return pkg.module.replace(/^\.\//, '');
  if (pkg.main) return pkg.main.replace(/^\.\//, '');
  return null;
}

// --- Main --------------------------------------------------------------------

async function main() {
  rmSync(TMP_DIR, { recursive: true, force: true });
  rmSync(join(VENDOR_DIR, 'xterm'), { recursive: true, force: true });
  rmSync(join(VENDOR_DIR, 'cm'), { recursive: true, force: true });
  mkdirSync(join(VENDOR_DIR, 'xterm'), { recursive: true });
  mkdirSync(TMP_DIR, { recursive: true });

  const imports = {};
  const manifest = [];

  // 1. xterm.js — copy only the pinned runtime files.
  for (const spec of XTERM_PKGS) {
    await registryMeta(spec.name, spec.version);
    const { pkgDir, sha256: sum } = await extractTarball(spec.name, spec.version);
    for (const [from, to] of Object.entries(spec.files)) {
      copyFileSync(join(pkgDir, from), join(VENDOR_DIR, 'xterm', to));
    }
    manifest.push({ name: spec.name, version: spec.version, sha256: sum });
    console.log(`xterm: ${spec.name}@${spec.version} -> web/vendor/xterm/`);
  }
  imports['@xterm/xterm'] = '/vendor/xterm/xterm.mjs';
  imports['@xterm/addon-fit'] = '/vendor/xterm/addon-fit.mjs';
  imports['@xterm/addon-web-links'] = '/vendor/xterm/addon-web-links.mjs';

  // 2. CodeMirror 6 — resolve the transitive closure from registry metadata.
  const seen = new Map(); // name -> version
  const visit = async (name, version) => {
    if (seen.has(name)) return;
    const meta = await registryMeta(name, version);
    seen.set(name, meta.version);
    for (const dep of Object.keys(meta.dependencies || {})) {
      // Ranges in the CM6 tree are ^-style; "latest" satisfies them in practice.
      // The resolved version is recorded in MANIFEST.json for reproducibility.
      await visit(dep, 'latest');
    }
  };
  for (const root of CM_ROOTS) {
    const at = root.lastIndexOf('@');
    const name = at > 0 ? root.slice(0, at) : root;
    const version = at > 0 ? root.slice(at + 1) : 'latest';
    await visit(name, version);
  }

  for (const [name, version] of [...seen.entries()].sort()) {
    const meta = await registryMeta(name, version);
    const entry = entryOf(meta);
    if (!entry) throw new Error(`cannot resolve ESM entry for ${name}@${version}`);
    const { pkgDir, sha256: sum } = await extractTarball(name, version);
    const entryPath = join(pkgDir, entry);
    if (!existsSync(entryPath)) {
      throw new Error(`entry ${entry} missing in ${name}@${version} tarball`);
    }
    const code = readFileSync(entryPath, 'utf8');
    if (!/\bexport\b/.test(code)) {
      throw new Error(`entry ${entry} of ${name}@${version} does not look like ESM`);
    }
    stripFiles(pkgDir);
    copyDir(pkgDir, join(VENDOR_DIR, 'cm', name));
    imports[name] = `/vendor/cm/${name}/${entry}`;
    manifest.push({ name, version, sha256: sum });
    console.log(`cm: ${name}@${version} -> ${imports[name]}`);
  }

  // 3. Import map (inlined into index.html; JSON kept as source of truth).
  const map = { imports: Object.fromEntries(Object.entries(imports).sort()) };
  writeFileSync(join(VENDOR_DIR, 'import-map.json'), JSON.stringify(map, null, 2) + '\n');
  writeFileSync(
    join(VENDOR_DIR, 'MANIFEST.json'),
    JSON.stringify({ packages: manifest }, null, 2) + '\n',
  );

  rmSync(TMP_DIR, { recursive: true, force: true });
  console.log(`\nOK: ${manifest.length} packages vendored; import map -> web/vendor/import-map.json`);
}

main().catch((err) => {
  console.error('vendor-prepare failed:', err.message);
  process.exitCode = 1;
});
