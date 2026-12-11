import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

test('build output publishes English llms files', async () => {
  const llms = await readFile(new URL('./dist/llms.txt', import.meta.url), 'utf8')
  const full = await readFile(new URL('./dist/llms-full.txt', import.meta.url), 'utf8')
  const cli = await readFile(new URL('./dist/reference/cli-commands.md', import.meta.url), 'utf8')
  const home = await readFile(new URL('./dist/index.html', import.meta.url), 'utf8')

  assert.ok(llms.startsWith('# Govard'), 'llms.txt must start with the site H1')
  assert.match(llms, /^>/m, 'llms.txt must carry a blockquote summary')
  assert.ok(llms.includes('https://govard.ddtcorex.com/reference/cli-commands.md'), 'llms.txt must link the CLI Markdown page')
  assert.equal(llms.includes('/vi/'), false, 'the English root index must not list Vietnamese pages')
  assert.ok(full.length > llms.length, 'llms-full.txt must be larger than the index')
  assert.ok(cli.includes('# CLI Commands'), 'per page Markdown must contain the page content')
  assert.equal(cli.includes('<main'), false, 'per page Markdown must not contain layout HTML')
  for (const [name, text] of [['llms.txt', llms], ['llms-full.txt', full], ['cli.md', cli]]) {
    assert.equal(/[\u2014\u2013]/.test(text), false, `${name} must not carry em or en dashes`)
  }
  assert.equal(home.includes('https://govard.ddtcorex.com/.md'), false, 'homepage must not link a Markdown file the plugin does not generate')
})
