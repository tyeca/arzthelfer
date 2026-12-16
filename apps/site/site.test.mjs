// node --test apps/site/site.test.mjs   (no dependencies)
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, readFileSync, readdirSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { build, estimate, languages } from './build.mjs'
import pricing from './pricing.mjs'

const shape = (v) =>
  Array.isArray(v) ? v.map(shape) : v && typeof v === 'object' ? Object.fromEntries(Object.keys(v).sort().map((k) => [k, shape(v[k])])) : typeof v

test('every language has exactly the same keys and list lengths as German', () => {
  const [de, ...rest] = languages
  for (const t of rest) assert.deepEqual(shape(t), shape(de), `language ${t.lang}`)
})

test('estimate follows the price config', () => {
  const e = estimate(400, 2)
  assert.equal(e.minutes, 800)
  assert.equal(e.total, pricing.platformFee + 800 * pricing.perMinute)
  assert.equal(estimate(0, 2).perCall, 0)
})

test('build: pages exist, internal links resolve, no external resources', () => {
  const out = build(mkdtempSync(join(tmpdir(), 'site-')))
  const files = []
  const walk = (d) => readdirSync(d).forEach((f) => (statSync(join(d, f)).isDirectory() ? walk(join(d, f)) : files.push(join(d, f))))
  walk(out)
  for (const t of languages) for (const p of Object.values(t.paths)) assert.ok(existsSync(join(out, p, 'index.html')), p)

  for (const f of files.filter((f) => f.endsWith('.html'))) {
    const html = readFileSync(f, 'utf8')
    assert.doesNotMatch(html, /\{\{|undefined|NaN/, f)
    // Only same-origin scripts/styles: nothing loaded from third parties.
    for (const [, src] of html.matchAll(/(?:src|<link[^>]+href)="([^"]+)"/g)) {
      if (/^https:\/\/arzthelfer\.com\//.test(src)) continue // canonical/hreflang
      assert.ok(src.startsWith('/'), `${f}: external resource ${src}`)
    }
    for (const [, href] of html.matchAll(/<a[^>]+href="(\/[^"#]*)/g)) {
      const target = join(out, href.endsWith('/') ? `${href}index.html` : href)
      assert.ok(existsSync(target), `${f}: broken link ${href}`)
    }
    for (const [, id] of html.matchAll(/href="(?:\/[^"#]*)?#([^"]+)"/g)) {
      if (!html.includes(`id="${id}"`) && !f.match(/(impressum|datenschutz|imprint|privacy|404)/)) assert.fail(`${f}: missing anchor #${id}`)
    }
    assert.doesNotMatch(html, /<script(?![^>]*src="\/assets\/calc\.)/, `${f}: inline script`)
  }
})
