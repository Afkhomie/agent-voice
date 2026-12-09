#!/usr/bin/env node
/**
 * agent-voice npm shim.
 *
 * Resolves the native Go binary (cached under the XDG data dir), downloading
 * it from GitHub Releases when missing, then execs it with the user's args.
 * Falls back to `go install` when no release asset exists for the platform.
 * Zero dependencies — runs on plain Node >= 18.
 */
'use strict';

const { spawnSync, execFileSync } = require('child_process');
const fs = require('fs');
const https = require('https');
const os = require('os');
const path = require('path');

const REPO = 'Afkhomie/agent-voice';
const PKG = '@masterafk/agent-voice';

function dataDir() {
  const base = process.env.XDG_DATA_HOME || path.join(os.homedir(), '.local', 'share');
  return path.join(base, 'agent-voice');
}

function assetName() {
  const osName = { linux: 'linux', darwin: 'darwin', win32: 'windows' }[process.platform];
  const arch = { x64: 'amd64', arm64: 'arm64', ia32: '386' }[process.arch];
  if (!osName || !arch) return null;
  const ext = process.platform === 'win32' ? '.exe' : '';
  return `agent-voice-${osName}-${arch}${ext}`;
}

function binaryCandidates() {
  const exe = process.platform === 'win32' ? '.exe' : '';
  const name = 'agent-voice' + exe;
  const out = [];
  if (process.env.AGENT_VOICE_BIN) out.push(process.env.AGENT_VOICE_BIN);
  out.push(path.join(dataDir(), 'bin', name));
  // go install fallback location
  try {
    const gopath = execFileSync('go', ['env', 'GOPATH'], { encoding: 'utf8' }).trim();
    if (gopath) out.push(path.join(gopath, 'bin', name));
  } catch (_) { /* no go */ }
  return out;
}

function findBinary() {
  for (const p of binaryCandidates()) {
    try {
      fs.accessSync(p, fs.constants.X_OK);
      return p;
    } catch (_) {}
  }
  return null;
}

function download(url, dest) {
  return new Promise((resolve, reject) => {
    const file = fs.createWriteStream(dest);
    https.get(url, { headers: { 'User-Agent': PKG } }, (res) => {
      if (res.statusCode === 302 || res.statusCode === 301) {
        file.close();
        fs.unlink(dest, () => {});
        return resolve(download(res.headers.location, dest));
      }
      if (res.statusCode !== 200) {
        file.close();
        fs.unlink(dest, () => {});
        return reject(new Error(`HTTP ${res.statusCode} for ${url}`));
      }
      res.pipe(file);
      file.on('finish', () => file.close(resolve));
    }).on('error', (e) => { file.close(); fs.unlink(dest, () => {}); reject(e); });
  });
}

async function ensureBinary() {
  const existing = findBinary();
  if (existing) return existing;

  const asset = assetName();
  const binDir = path.join(dataDir(), 'bin');
  const dest = path.join(binDir, 'agent-voice' + (process.platform === 'win32' ? '.exe' : ''));

  if (asset) {
    const url = `https://github.com/${REPO}/releases/latest/download/${asset}`;
    try {
      fs.mkdirSync(binDir, { recursive: true });
      process.stderr.write(`[agent-voice] downloading ${asset} ...\n`);
      await download(url, dest);
      if (process.platform !== 'win32') fs.chmodSync(dest, 0o755);
      return dest;
    } catch (e) {
      process.stderr.write(`[agent-voice] release download failed (${e.message}); trying go install\n`);
    }
  }

  // fallback: go install from source
  try {
    execFileSync('go', ['install', `${REPO}/cmd/agent-voice@latest`], { stdio: 'inherit' });
    const installed = findBinary();
    if (installed) return installed;
  } catch (_) {}

  throw new Error(
    `Could not obtain the agent-voice binary.\n` +
    `Install Go and run: go install ${REPO}/cmd/agent-voice@latest\n` +
    `Or build from source: https://github.com/${REPO}`
  );
}

async function main() {
  const args = process.argv.slice(2);
  const ensureOnly = args[0] === '--ensure-binary';

  const bin = await ensureBinary();
  if (ensureOnly) {
    process.stdout.write(bin + '\n');
    return;
  }

  const res = spawnSync(bin, args, { stdio: 'inherit' });
  if (res.error) {
    console.error(`[agent-voice] failed to run ${bin}: ${res.error.message}`);
    process.exit(1);
  }
  process.exit(res.status === null ? 1 : res.status);
}

main().catch((e) => {
  console.error(`[agent-voice] ${e.message}`);
  process.exit(1);
});
