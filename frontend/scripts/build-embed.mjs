// 供 backend/internal/web/embed.go 的 `//go:generate` 调用的薄壳构建脚本：
// - 锁文件未变时跳过重复 `npm ci`；
// - 本地开发默认仅跑 `npm run build:only`（约 1–2s）；
// - CI 或显式设置 FIZZRA_EMBED_VERIFY=1 时直接委托给 `npm run verify`（以 package.json 为唯一真相源）；
// - 构建后自动保底保留 backend/internal/web/dist/.gitkeep。
import { createHash } from 'node:crypto'
import { spawnSync } from 'node:child_process'
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const frontendDir = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const distDir = resolve(frontendDir, '..', 'backend', 'internal', 'web', 'dist')
const gitkeepPath = resolve(distDir, '.gitkeep')
const lockPath = resolve(frontendDir, 'package-lock.json')
const nodeModulesDir = resolve(frontendDir, 'node_modules')
const stampPath = resolve(nodeModulesDir, '.fizzra-lock.sha256')

const isWin = process.platform === 'win32'
const fullVerify = process.env.CI === 'true' || process.env.FIZZRA_EMBED_VERIFY === '1'
const startedAt = Date.now()

function run(cmd, args) {
  const res = spawnSync(cmd, args, {
    cwd: frontendDir,
    stdio: 'inherit',
    shell: isWin,
  })
  if (res.error) {
    console.error(`[build-embed] ${cmd} ${args.join(' ')} failed:`, res.error.message)
    process.exit(1)
  }
  if (res.status !== 0) process.exit(res.status ?? 1)
}

function ensureDependencies() {
  const expectedHash = existsSync(lockPath)
    ? createHash('sha256').update(readFileSync(lockPath)).digest('hex')
    : ''
  const hasNodeModules = existsSync(resolve(nodeModulesDir, '.bin'))
  const installedHash = existsSync(stampPath) ? readFileSync(stampPath, 'utf8').trim() : ''

  if (hasNodeModules && expectedHash) {
    if (installedHash === expectedHash) return
    if (installedHash === '' && existsSync(resolve(nodeModulesDir, '.package-lock.json'))) {
      writeFileSync(stampPath, expectedHash + '\n')
      return
    }
  }

  console.log('[build-embed] installing frontend dependencies (npm ci)...')
  run('npm', ['ci'])
  if (expectedHash) writeFileSync(stampPath, expectedHash + '\n')
}

ensureDependencies()
run('npm', ['run', fullVerify ? 'verify' : 'build:only'])

mkdirSync(distDir, { recursive: true })
if (!existsSync(gitkeepPath)) writeFileSync(gitkeepPath, '')

const elapsed = ((Date.now() - startedAt) / 1000).toFixed(2)
console.log(`[build-embed] done in ${elapsed}s (${fullVerify ? 'verify' : 'fast'})`)
