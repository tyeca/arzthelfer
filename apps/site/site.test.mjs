// node --test apps/site/site.test.mjs   (no dependencies)
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, readFileSync, readdirSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { build, estimate, languages } from './build.mjs'
import pricing from './pricing.mjs'
import hosts from './hosts.mjs'

const shape = (v) =>
  Array.isArray(v) ? v.map(shape) : v && typeof v === 'object' ? Object.fromEntries(Object.keys(v).sort().map((k) => [k, shape(v[k])])) : typeof v

test('every language has exactly the same keys and list lengths as German', () => {
  const [de, ...rest] = languages
  for (const t of rest) assert.deepEqual(shape(t), shape(de), `language ${t.lang}`)
})

test('booking page: form fields match the booking API', () => {
  const out = build(mkdtempSync(join(tmpdir(), 'site-')))
  for (const t of languages) {
    const html = readFileSync(join(out, t.paths.booking, 'index.html'), 'utf8')
    for (const n of ['name', 'practice', 'email', 'phone', 'note', 'privacy', 'website']) assert.match(html, new RegExp(`name="${n}"`), `${t.lang}: field ${n}`)
    assert.match(html, /data-i18n="\{/)
    assert.match(html, /\/assets\/termin\.[0-9a-f]+\.js/)
  }
})

// The Docker build copies only apps/site; the CI job "site" runs this with the whole repo.
const composeFile = new URL('../../deploy/docker-compose.nginx.yml', import.meta.url)
test('hosts on the page match BOOKING_HOSTS of the booking service', { skip: !existsSync(composeFile) && 'compose file not in this build context' }, () => {
  const compose = readFileSync(composeFile, 'utf8')
  const spec = compose.match(/BOOKING_HOSTS: "([^"]+)"/)[1]
  const service = spec.split(';').map((item) => {
    const [id, rest] = item.split('=')
    const parts = rest.split('|')
    return { id, name: parts[0], langs: parts[2].split(',') }
  })
  assert.deepEqual(service, hosts.map(({ id, name, langs }) => ({ id, name, langs })))
  for (const t of languages) for (const h of hosts) for (const l of h.langs) assert.ok(t.booking.langNames[l], `${t.lang}: name of language ${l}`)
  for (const h of hosts) if (h.photo) assert.ok(existsSync(new URL(`./static${h.photo}`, import.meta.url)), h.photo)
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
    for (const [, path, id] of html.matchAll(/href="(\/[^"#]*)?#([^"]+)"/g)) {
      const page = path ? readFileSync(join(out, path.endsWith('/') ? `${path}index.html` : path), 'utf8') : html
      assert.ok(page.includes(`id="${id}"`), `${f}: missing anchor ${path || ''}#${id}`)
    }
    assert.doesNotMatch(html, /<script(?![^>]*src="\/assets\/(calc|termin)\.[0-9a-f]+\.js")/, `${f}: inline script`)
  }
})
