import { readdir, readFile, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const dist = fileURLToPath(new URL('../.vitepress/dist/', import.meta.url))

async function generatedFiles(dir) {
  const entries = await readdir(dir, { withFileTypes: true })
  const files = []
  for (const entry of entries) {
    const full = join(dir, entry.name)
    if (entry.isDirectory()) files.push(...(await generatedFiles(full)))
    else if (entry.name.endsWith('.txt') || entry.name.endsWith('.md')) files.push(full)
  }
  return files
}

let changed = 0
for (const file of await generatedFiles(dist)) {
  const text = await readFile(file, 'utf8')
  const normalized = text.replace(/\u2014/g, ',').replace(/\u2013/g, '-')
  if (normalized !== text) {
    await writeFile(file, normalized, 'utf8')
    changed += 1
  }
}

console.log(`normalized punctuation in ${changed} generated llms files`)
