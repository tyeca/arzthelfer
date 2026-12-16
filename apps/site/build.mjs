// Static build of the public website (arzthelfer.com). No dependencies, no
// framework: pages are plain HTML + one CSS file. The only script is the cost
// calculator (calc.js, same-origin file, works as progressive enhancement:
// without it the calculator shows the default example).
//
//   node apps/site/build.mjs            -> apps/site/dist/
//   SITE_URL=https://arzthelfer.com SITE_CONTACT_EMAIL=kontakt@arzthelfer.com node apps/site/build.mjs
//
// Languages: one file per language in content/. The first one (de) is the
// default and lives at the domain root; the others under /<lang>/.
import { cpSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { createHash } from 'node:crypto'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import de from './content/de.mjs'
import en from './content/en.mjs'
import pricing from './pricing.mjs'
import hosts from './hosts.mjs'

export const languages = [de, en]

const here = dirname(fileURLToPath(import.meta.url))
const SITE_URL = (process.env.SITE_URL || 'https://arzthelfer.com').replace(/\/+$/, '')
const EMAIL = process.env.SITE_CONTACT_EMAIL || 'kontakt@arzthelfer.com'
const YEAR = new Date().getFullYear()

// Same formula as static/calc.js (the browser version of the calculator).
export function estimate(calls, minutesPerCall) {
  const minutes = Math.round(calls * minutesPerCall)
  const usage = minutes * pricing.perMinute
  const total = pricing.platformFee + usage
  return { minutes, usage, total, perCall: calls > 0 ? total / calls : 0 }
}
const money = (t, n, d) =>
  new Intl.NumberFormat(t.locale.replace('_', '-'), { style: 'currency', currency: 'EUR', minimumFractionDigits: d, maximumFractionDigits: d }).format(n)
const num = (t, n) => new Intl.NumberFormat(t.locale.replace('_', '-'), { maximumFractionDigits: 1 }).format(n)

const esc = (s) =>
  String(s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c])

// Simple 24px stroke icons (own drawings in the lucide style).
const icons = {
  bell: '<path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/>',
  check: '<rect x="3" y="4" width="18" height="18" rx="2"/><path d="M16 2v4M8 2v4M3 10h18"/><path d="m9 16 2 2 4-4"/>',
  swap: '<path d="M8 3 4 7l4 4"/><path d="M4 7h16"/><path d="m16 21 4-4-4-4"/><path d="M20 17H4"/>',
  phone: '<path d="M22 16.9v3a2 2 0 0 1-2.2 2 19.8 19.8 0 0 1-8.6-3.1 19.5 19.5 0 0 1-6-6A19.8 19.8 0 0 1 2.1 4.2 2 2 0 0 1 4.1 2h3a2 2 0 0 1 2 1.7c.1.9.4 1.8.7 2.7a2 2 0 0 1-.5 2.1L8 9.8a16 16 0 0 0 6 6l1.3-1.3a2 2 0 0 1 2.1-.4c.9.3 1.8.6 2.7.7a2 2 0 0 1 1.7 2z"/>',
  repeat: '<path d="m17 2 4 4-4 4"/><path d="M3 11v-1a4 4 0 0 1 4-4h14"/><path d="m7 22-4-4 4-4"/><path d="M21 13v1a4 4 0 0 1-4 4H3"/>',
  list: '<path d="M9 6h11M9 12h11M9 18h11"/><path d="m3 6 1 1 2-2M3 12l1 1 2-2M3 18l1 1 2-2"/>',
  shield: '<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><path d="m9 12 2 2 4-4"/>',
  tick: '<path d="M20 6 9 17l-5-5"/>',
  calendar: '<rect x="3" y="4" width="18" height="18" rx="2"/><path d="M16 2v4M8 2v4M3 10h18"/>',
  clock: '<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>',
  video: '<path d="m16 13 5.2 3.1a.5.5 0 0 0 .8-.4V8.3a.5.5 0 0 0-.8-.4L16 11"/><rect x="2" y="6" width="14" height="12" rx="2"/>',
  left: '<path d="m15 18-6-6 6-6"/>',
  right: '<path d="m9 18 6-6-6-6"/>',
  mail: '<rect x="2" y="4" width="20" height="16" rx="2"/><path d="m22 7-10 6L2 7"/>',
  globe: '<circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15 15 0 0 1 0 20 15 15 0 0 1 0-20"/>',
  logo: '<path d="M12 21s-7-4.4-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 11c0 5.6-7 10-7 10z"/><path d="M8.5 12h2l1-2 1.5 4 1-2h1.5"/>',
}
const icon = (name, cls = 'icon') =>
  `<svg class="${cls}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${icons[name]}</svg>`

const mailto = (t) =>
  `mailto:${EMAIL}?subject=${encodeURIComponent(t.contact.subject)}&body=${encodeURIComponent(t.contact.body)}`

function langSwitch(t, page) {
  const links = languages
    .map((l) =>
      l.lang === t.lang
        ? `<span class="lang-current" aria-current="true">${l.lang.toUpperCase()}</span>`
        : `<a href="${l.paths[page] || l.paths.home}" hreflang="${l.lang}" lang="${l.lang}" title="${esc(l.name)}">${l.lang.toUpperCase()}</a>`,
    )
    .join('')
  return `<nav class="lang" aria-label="${esc(t.nav.language)}">${icon('globe')}${links}</nav>`
}

function header(t, page) {
  const h = t.paths.home
  const anchors = page === 'home' ? '' : h
  const items = ['features', 'how', 'security', 'pricing', 'faq']
    .map((k) => `<a href="${anchors}#${k}">${esc(t.nav[k])}</a>`)
    .join('')
  return `<header class="topbar">
  <div class="wrap topbar-in">
    <a class="brand" href="${h}">${icon('logo', 'brand-mark')}<span>Arzthelfer <b>AI</b></span></a>
    <nav class="menu" aria-label="${esc(t.nav.menu)}">${items}</nav>
    <div class="top-actions">
      ${langSwitch(t, page)}
      <a class="btn btn-primary btn-sm" href="${t.paths.booking}">${esc(t.nav.cta)}</a>
    </div>
  </div>
</header>`
}

function footer(t, page) {
  return `<footer class="footer">
  <div class="wrap footer-in">
    <div>
      <a class="brand" href="${t.paths.home}">${icon('logo', 'brand-mark')}<span>Arzthelfer <b>AI</b></span></a>
      <p class="muted">${esc(t.footer.tagline)}</p>
    </div>
    <nav class="footer-links">
      <a href="${t.paths.imprint}">${esc(t.footer.imprint)}</a>
      <a href="${t.paths.privacy}">${esc(t.footer.privacy)}</a>
      <a href="mailto:${EMAIL}">${esc(EMAIL)}</a>
    </nav>
    ${langSwitch(t, page)}
  </div>
  <div class="wrap copyright muted">© ${YEAR} Arzthelfer AI. ${esc(t.footer.rights)}</div>
</footer>`
}

function layout(t, page, { title, description, body, cssHref, jsHref = '', noindex = false }) {
  const alternates =
    page === '404'
      ? ''
      : languages
          .map((l) => `<link rel="alternate" hreflang="${l.lang}" href="${SITE_URL}${l.paths[page]}">`)
          .concat(`<link rel="alternate" hreflang="x-default" href="${SITE_URL}${languages[0].paths[page]}">`)
          .join('\n')
  const canonical = page === '404' ? '' : `<link rel="canonical" href="${SITE_URL}${t.paths[page]}">`
  return `<!doctype html>
<html lang="${t.lang}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${esc(title)}</title>
<meta name="description" content="${esc(description)}">
${noindex ? '<meta name="robots" content="noindex">' : ''}
${canonical}
${alternates}
<meta property="og:type" content="website">
<meta property="og:site_name" content="Arzthelfer AI">
<meta property="og:title" content="${esc(title)}">
<meta property="og:description" content="${esc(description)}">
<meta property="og:locale" content="${t.locale}">
<meta name="theme-color" content="#12524d">
<link rel="icon" href="/favicon.svg" type="image/svg+xml">
<link rel="preload" href="/fonts/nunito-latin.woff2" as="font" type="font/woff2" crossorigin>
<link rel="stylesheet" href="${cssHref}">
${jsHref ? `<script src="${jsHref}" defer></script>` : ''}
</head>
<body>
<a class="skip" href="#main">${t.lang === 'de' ? 'Zum Inhalt springen' : 'Skip to content'}</a>
${header(t, page)}
<main id="main">
${body}
</main>
${footer(t, page)}
</body>
</html>
`
}

function home(t) {
  const m = t.mock
  const mock = `<figure class="mock card" aria-label="${esc(m.label)}">
  <figcaption class="mock-head"><span class="dot"></span>${esc(m.label)}<span class="pill pill-ok">${icon('tick')}${esc(m.status)}</span></figcaption>
  <div class="chat">
    ${m.lines.map(([who, text]) => `<p class="bubble bubble-${who}">${esc(text)}</p>`).join('\n    ')}
  </div>
  <dl class="mock-result">
    <dt class="mock-result-title">${esc(m.result)}</dt><dd></dd>
    ${m.fields.map(([k, v]) => `<dt>${esc(k)}</dt><dd>${esc(v)}</dd>`).join('')}
  </dl>
</figure>`

  const section = (id, s, inner, cls = '') => `<section id="${id}" class="section ${cls}">
  <div class="wrap">
    <div class="section-head">
      <p class="kicker">${esc(s.kicker)}</p>
      <h2>${esc(s.title)}</h2>
      ${s.lead ? `<p class="lead">${esc(s.lead)}</p>` : ''}
    </div>
    ${inner}
  </div>
</section>`

  const features = `<div class="grid grid-3">
    ${t.features.items
      .map(([ic, h, p]) => `<article class="card feature"><span class="feature-icon">${icon(ic)}</span><h3>${esc(h)}</h3><p>${esc(p)}</p></article>`)
      .join('\n    ')}
  </div>`

  const how = `<ol class="steps">
    ${t.how.steps.map(([h, p], i) => `<li class="card step"><span class="step-no">${i + 1}</span><h3>${esc(h)}</h3><p>${esc(p)}</p></li>`).join('\n    ')}
  </ol>`

  const security = `<div class="grid grid-3">
    ${t.security.items
      .map(([h, p]) => `<article class="card sec-item">${icon('shield', 'icon sec-icon')}<h3>${esc(h)}</h3><p>${esc(p)}</p></article>`)
      .join('\n    ')}
  </div>
  <p class="note card">${t.security.note}</p>`

  const P = t.pricing
  const C0 = pricing.calculator
  const est = estimate(C0.calls.default, C0.minutes.default)
  const fmt = (n, d = 0) => money(t, n, d)
  const range = (id, cfg, label, unit) => `<div class="field">
        <label for="${id}">${esc(label)}</label>
        <div class="field-row">
          <input type="range" id="${id}" min="${cfg.min}" max="${cfg.max}" step="${cfg.step}" value="${cfg.default}">
          <output for="${id}" id="${id}-out">${esc(num(t, cfg.default))}${unit ? ` ${esc(unit)}` : ''}</output>
        </div>
      </div>`
  const pricingHtml = `<div class="pricing-grid">
    <article class="card plan plan-popular">
      <h3>${esc(P.planName)}</h3>
      <p class="muted">${esc(P.planFor)}</p>
      <p class="price"><span class="amount">${fmt(pricing.platformFee)}</span> <span class="per">${esc(P.month)}</span></p>
      <p class="price-minutes"><span class="muted">${esc(P.plus)}</span> <strong>${fmt(pricing.perMinute, 2)}</strong> <span class="per">${esc(P.perMinute)}</span><br><span class="muted small">${esc(P.minutesLabel)}</span></p>
      <ul class="ticks">${P.features.map((f) => `<li>${icon('tick')}${esc(f)}</li>`).join('')}</ul>
      <a class="btn btn-primary" href="${t.paths.booking}">${esc(P.choose)}</a>
    </article>
    <form class="card calc" id="rechner" data-lang="${t.locale.replace('_', '-')}" data-fee="${pricing.platformFee}" data-per-minute="${pricing.perMinute}" data-min-unit="${esc(P.calc.minutesUnit)}" aria-labelledby="calc-title">
      <h3 id="calc-title">${esc(P.calc.title)}</h3>
      <p class="muted">${esc(P.calc.lead)}</p>
      ${range('calc-calls', C0.calls, P.calc.calls, '')}
      ${range('calc-minutes', C0.minutes, P.calc.minutes, P.calc.minutesUnit)}
      <dl class="calc-sum">
        <dt>${esc(P.calc.fee)}</dt><dd>${fmt(pricing.platformFee, 2)}</dd>
        <dt>${esc(P.calc.usage)} <span class="muted" id="calc-usage-detail">(${esc(num(t, est.minutes))} × ${fmt(pricing.perMinute, 2)})</span></dt><dd id="calc-usage">${fmt(est.usage, 2)}</dd>
        <dt class="calc-total">${esc(P.calc.total)}</dt><dd class="calc-total" id="calc-total">${fmt(est.total, 2)}</dd>
        <dt>${esc(P.calc.perCall)}</dt><dd id="calc-per-call">${fmt(est.perCall, 2)}</dd>
      </dl>
    </form>
  </div>
  <div class="grid grid-2 extras">
    <div class="card extra"><h3>${esc(P.protection[0])}</h3><p>${esc(P.protection[1])}</p></div>
    <div class="card extra"><h3>${esc(P.mvz[0])}</h3><p>${esc(P.mvz[1])}</p></div>
  </div>
  <p class="footnote muted">${esc(P.footnote)}</p>`

  const faq = `<div class="faq">
    ${t.faq.items.map(([q, a]) => `<details class="card"><summary>${esc(q)}</summary><p>${esc(a)}</p></details>`).join('\n    ')}
  </div>`

  const C = t.contact
  const contact = `<section id="kontakt" class="section">
  <div class="wrap">
    <div class="cta card">
      <div>
        <p class="kicker">${esc(C.kicker)}</p>
        <h2>${esc(C.title)}</h2>
        <p class="lead">${esc(C.lead)}</p>
        <div class="cta-buttons">
          <a class="btn btn-primary btn-lg" href="${t.paths.booking}">${icon('calendar')}${esc(C.button)}</a>
          <a class="btn btn-ghost btn-lg" href="${esc(mailto(t))}">${icon('mail')}${esc(C.mail)}</a>
        </div>
        <p class="muted small">${esc(EMAIL)} · ${esc(C.hint)}</p>
      </div>
      <div class="cta-list">
        <p><strong>${esc(C.listTitle)}</strong></p>
        <ul class="ticks">${C.list.map((f) => `<li>${icon('tick')}${esc(f)}</li>`).join('')}</ul>
      </div>
    </div>
  </div>
</section>`

  const H = t.hero
  return `<section class="hero">
  <div class="wrap hero-in">
    <div class="hero-copy">
      <p class="badge">${esc(H.badge)}</p>
      <h1>${H.title}</h1>
      <p class="lead">${esc(H.lead)}</p>
      <div class="hero-cta">
        <a class="btn btn-primary btn-lg" href="${t.paths.booking}">${esc(H.primary)}</a>
        <a class="btn btn-ghost btn-lg" href="#pricing">${esc(H.secondary)}</a>
      </div>
      <ul class="hero-points">${H.points.map((p) => `<li>${icon('tick')}${esc(p)}</li>`).join('')}</ul>
    </div>
    ${mock}
  </div>
</section>
${section('features', t.features, features)}
${section('how', t.how, how, 'section-tint')}
${section('security', t.security, security)}
${section('pricing', P, pricingHtml, 'section-tint')}
${section('faq', t.faq, faq)}
${contact}`
}

const initials = (name) => name.split(/\s+/).map((w) => w[0]).join('').slice(0, 2)
const avatar = (h) =>
  h.photo
    ? `<img class="avatar" src="${esc(h.photo)}" alt="" width="56" height="56">`
    : `<span class="avatar" aria-hidden="true">${esc(initials(h.name))}</span>`

// One option per host and language; the page language is preselected.
function langOptions(t) {
  const opts = hosts.flatMap((host) => host.langs.map((lang) => ({ host, lang, selected: false })))
  const pick = opts.find((o) => o.lang === t.lang) || opts[0]
  pick.selected = true
  return opts
}

function bookingPage(t) {
  const B = t.booking
  // Texts for termin.js (read from a data attribute: no inline script, strict CSP).
  const i18n = {
    weekdays: B.weekdays, months: B.months, chooseDay: B.chooseDay, noSlots: B.noSlots, loading: B.loading,
    loadError: B.loadError, invalid: B.invalid, taken: B.taken, tooMany: B.tooMany, failed: B.failed,
    sending: B.sending, submit: B.submit, prev: B.prev, next: B.next,
  }
  const field = (id, label, type, opts = '') =>
    `<label class="bf" for="bk-${id}"><span>${esc(label)}</span><input id="bk-${id}" name="${id}" type="${type}" ${opts}></label>`
  return `<section class="book-hero">
  <div class="wrap">
    <h1>${esc(B.heading)}</h1>
    <p class="lead">${esc(B.sub)}</p>
  </div>
</section>
<section class="section book-section">
  <div class="wrap book-grid">
    <aside class="card book-info">
      <div class="host">
        <span class="avatars">${hosts.map((h) => avatar(h)).join('')}</span>
        <div><p class="host-name">${esc(hosts.map((h) => h.name).join(' · '))}</p><p class="muted small">${esc(B.team)}</p></div>
      </div>
      <h2>${esc(B.event)}</h2>
      <ul class="book-meta">
        <li>${icon('clock')}${esc(B.duration)}</li>
        <li>${icon('video')}${esc(B.video)}</li>
      </ul>
      <h3>${esc(B.introTitle)}</h3>
      ${B.intro.map((p) => `<p>${esc(p)}</p>`).join('\n      ')}
      <p><strong>${esc(B.introCta)}</strong></p>
    </aside>
    <div class="card book-app" id="booking" data-lang="${t.lang}" data-i18n="${esc(JSON.stringify(i18n))}">
      <noscript><p>${esc(B.noscript)} <a href="${esc(mailto(t))}">${esc(EMAIL)}</a></p></noscript>
      <div class="bk-step" id="bk-pick" hidden>
        <h2>${esc(B.callLang)}</h2>
        <p class="muted small">${esc(B.callLangHint)}</p>
        <div class="langs" id="bk-langs" role="radiogroup" aria-label="${esc(B.callLang)}">
          ${langOptions(t)
            .map(
              (o) => `<button type="button" class="lang-opt${o.selected ? ' is-selected' : ''}" role="radio" aria-checked="${o.selected}" data-host="${o.host.id}" data-lang="${o.lang}">${avatar(o.host)}<span><strong>${esc(B.langNames[o.lang] || o.lang)}</strong><span class="muted small">${esc(o.host.name)}</span></span></button>`,
            )
            .join('\n          ')}
        </div>
        <h2 class="pick-date">${esc(B.pickDate)}</h2>
        <div class="cal-head">
          <button type="button" class="icon-btn" id="bk-prev" aria-label="${esc(B.prev)}">${icon('left')}</button>
          <p class="cal-title" id="bk-month" aria-live="polite"></p>
          <button type="button" class="icon-btn" id="bk-next" aria-label="${esc(B.next)}">${icon('right')}</button>
        </div>
        <div class="cal" id="bk-cal" role="grid"></div>
        <p class="muted small tz">${icon('globe')}${esc(B.timezone)}</p>
        <div class="slots" id="bk-slots" aria-live="polite"></div>
      </div>
      <form class="bk-step" id="bk-form" hidden novalidate>
        <div class="bk-chosen"><span>${icon('calendar')}<strong id="bk-chosen"></strong></span><button type="button" class="link-btn" id="bk-change">${esc(B.change)}</button></div>
        <h2>${esc(B.formTitle)}</h2>
        ${field('name', B.name, 'text', 'required maxlength="100" autocomplete="name"')}
        ${field('practice', B.practice, 'text', 'required maxlength="150" autocomplete="organization"')}
        ${field('email', B.email, 'email', 'required maxlength="254" autocomplete="email"')}
        ${field('phone', B.phone, 'tel', 'maxlength="40" autocomplete="tel"')}
        <label class="bf" for="bk-note"><span>${esc(B.note)}</span><textarea id="bk-note" name="note" rows="3" maxlength="1000" placeholder="${esc(B.notePlaceholder)}"></textarea></label>
        <label class="hp" aria-hidden="true">Website<input name="website" tabindex="-1" autocomplete="off"></label>
        <label class="check" for="bk-privacy"><input id="bk-privacy" name="privacy" type="checkbox" required><span>${B.privacy.replace('{{privacy}}', t.paths.privacy)}</span></label>
        <p class="muted small">${esc(B.noPatientData)}</p>
        <p class="bk-error" id="bk-error" role="alert" hidden></p>
        <button class="btn btn-primary btn-lg" type="submit" id="bk-submit">${esc(B.submit)}</button>
      </form>
      <div class="bk-step bk-done" id="bk-done" hidden>
        <span class="done-icon">${icon('tick')}</span>
        <h2>${esc(B.doneTitle)}</h2>
        <p class="done-when" id="bk-when"></p>
        <p class="muted">${esc(B.doneText)}</p>
        <a class="btn btn-ghost" href="${t.paths.home}">${esc(B.back)}</a>
      </div>
    </div>
  </div>
</section>`
}

const legal = (t, key) => `<section class="section legal">
  <div class="wrap narrow card">
    <h1>${esc(t[key].title)}</h1>
    ${t[key].html.replaceAll('{{email}}', esc(EMAIL))}
  </div>
</section>`

export function build(outDir = join(here, 'dist')) {
  rmSync(outDir, { recursive: true, force: true })
  mkdirSync(join(outDir, 'assets'), { recursive: true })

  // Content hash in the CSS name: the file can be cached forever.
  const css = readFileSync(join(here, 'site.css'))
  const cssName = `site.${createHash('sha256').update(css).digest('hex').slice(0, 10)}.css`
  writeFileSync(join(outDir, 'assets', cssName), css)
  const cssHref = `/assets/${cssName}`
  const js = readFileSync(join(here, 'calc.js'))
  const jsName = `calc.${createHash('sha256').update(js).digest('hex').slice(0, 10)}.js`
  writeFileSync(join(outDir, 'assets', jsName), js)
  const jsHref = `/assets/${jsName}`
  const bjs = readFileSync(join(here, 'termin.js'))
  const bookingJs = `/assets/termin.${createHash('sha256').update(bjs).digest('hex').slice(0, 10)}.js`
  writeFileSync(join(outDir, bookingJs), bjs)
  cpSync(join(here, 'static'), outDir, { recursive: true })

  const write = (path, html) => {
    const file = join(outDir, path.endsWith('/') ? `${path}index.html` : path)
    mkdirSync(dirname(file), { recursive: true })
    writeFileSync(file, html)
  }

  for (const t of languages) {
    write(t.paths.home, layout(t, 'home', { ...t.meta, body: home(t), cssHref, jsHref }))
    write(t.paths.booking, layout(t, 'booking', { title: t.booking.title, description: t.booking.description, body: bookingPage(t), cssHref, jsHref: bookingJs }))
    for (const key of ['imprint', 'privacy']) {
      write(
        t.paths[key],
        layout(t, key, { title: `${t[key].title} · Arzthelfer AI`, description: t.meta.description, body: legal(t, key), cssHref, noindex: true }),
      )
    }
  }

  const d = languages[0]
  write(
    '/404.html',
    layout(d, '404', {
      title: `${d.notFound.title} · Arzthelfer AI`,
      description: d.meta.description,
      cssHref,
      noindex: true,
      body: `<section class="section legal"><div class="wrap narrow card"><h1>${esc(d.notFound.title)}</h1><p>${esc(d.notFound.text)}</p><p><a class="btn btn-primary" href="/">${esc(d.notFound.back)}</a> <a class="btn btn-ghost" href="/en/">${esc(en.notFound.back)}</a></p></div></section>`,
    }),
  )

  const urls = ['home', 'booking']
    .flatMap((page) =>
      languages.map(
        (t) => `  <url><loc>${SITE_URL}${t.paths[page]}</loc>${languages
          .map((l) => `<xhtml:link rel="alternate" hreflang="${l.lang}" href="${SITE_URL}${l.paths[page]}"/>`)
          .join('')}</url>`,
      ),
    )
    .join('\n')
  write(
    '/sitemap.xml',
    `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">\n${urls}\n</urlset>\n`,
  )
  write('/robots.txt', `User-agent: *\nAllow: /\nSitemap: ${SITE_URL}/sitemap.xml\n`)
  return outDir
}

if (process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1]) {
  console.log(`built ${build()}`)
}
