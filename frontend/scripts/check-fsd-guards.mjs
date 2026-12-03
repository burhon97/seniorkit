// Proves the FSD lint guards fire: plants violating files under src/, runs
// ESLint and steiger, asserts each violation is reported, then removes them.
import { execFileSync } from 'node:child_process'
import { mkdirSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { ESLint } from 'eslint'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const probe = 'fsdprobe'
const planted = {
  [`src/features/${probe}/model/value.ts`]: 'export const featureValue = 1\n',
  [`src/features/${probe}/index.ts`]: "export { featureValue } from './model/value'\n",
  // Upward import: entities must not depend on features.
  [`src/entities/${probe}/model/value.ts`]:
    `import { featureValue } from '@/features/${probe}'\n\nexport const entityValue = featureValue + 1\n`,
  [`src/entities/${probe}/index.ts`]: "export { entityValue } from './model/value'\n",
  // Deep import past the slice's public API.
  [`src/widgets/${probe}/model/value.ts`]:
    `import { entityValue } from '@/entities/${probe}/model/value'\n\nexport const widgetValue = entityValue\n`,
  [`src/widgets/${probe}/index.ts`]: "export { widgetValue } from './model/value'\n",
  // Legal: pages -> widgets through the public API. Must stay clean.
  [`src/pages/${probe}/model/value.ts`]:
    `import { widgetValue } from '@/widgets/${probe}'\n\nexport const pageValue = widgetValue\n`,
  [`src/pages/${probe}/index.ts`]: "export { pageValue } from './model/value'\n",
}
const dirs = ['features', 'entities', 'widgets', 'pages'].map((l) => join(root, 'src', l, probe))

function plant() {
  for (const [rel, content] of Object.entries(planted)) {
    const file = join(root, rel)
    mkdirSync(dirname(file), { recursive: true })
    writeFileSync(file, content)
  }
}

async function eslintRules(rel) {
  const [result] = await new ESLint({ cwd: root }).lintFiles([rel])
  return result.messages.map((m) => m.ruleId)
}

function steigerOutput() {
  try {
    execFileSync('pnpm', ['exec', 'steiger', './src'], { cwd: root, stdio: 'pipe', encoding: 'utf8' })
    return ''
  } catch (err) {
    return `${err.stdout}${err.stderr}`
  }
}

const failures = []
try {
  plant()
  const upward = await eslintRules(`src/entities/${probe}/model/value.ts`)
  if (!upward.includes('boundaries/dependencies')) {
    failures.push(`ESLint did not flag entities -> features import (got: ${upward.join(', ') || 'none'})`)
  }
  const downward = await eslintRules(`src/pages/${probe}/model/value.ts`)
  if (downward.includes('boundaries/dependencies')) {
    failures.push('ESLint flagged a legal pages -> widgets import')
  }
  if (!steigerOutput().includes('fsd/no-public-api-sidestep')) {
    failures.push('steiger did not flag the deep import past entities public API')
  }
} finally {
  for (const dir of dirs) rmSync(dir, { recursive: true, force: true })
}

if (failures.length > 0) {
  console.error(failures.map((f) => `FAIL: ${f}`).join('\n'))
  process.exit(1)
}
console.log('FSD guards OK: layer violation and public-API sidestep are both rejected.')
