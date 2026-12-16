// Booking page (/termin/, /en/book/): month calendar with free slots and the
// booking form. Talks only to our own server (/booking/...); texts come from
// the data-i18n attribute that build.mjs writes. No external code, no cookies.
;(function () {
  'use strict'
  var root = document.getElementById('booking')
  if (!root || !window.fetch) return
  var T = JSON.parse(root.dataset.i18n)
  var lang = root.dataset.lang
  var $ = function (id) {
    return document.getElementById(id)
  }
  var pick = $('bk-pick')
  var form = $('bk-form')
  var done = $('bk-done')
  var cal = $('bk-cal')
  var slotsBox = $('bk-slots')
  var errBox = $('bk-error')
  var langs = $('bk-langs')
  var sel = langs.querySelector('.is-selected')
  var state = { host: sel.dataset.host, callLang: sel.dataset.lang, month: null, first: null, last: null, days: {}, day: null, start: null }

  function show(step) {
    ;[pick, form, done].forEach(function (el) {
      el.hidden = el !== step
    })
  }
  function el(tag, cls, text) {
    var e = document.createElement(tag)
    if (cls) e.className = cls
    if (text != null) e.textContent = text
    return e
  }
  function pad(n) {
    return (n < 10 ? '0' : '') + n
  }
  function ym(y, m) {
    return y + '-' + pad(m)
  }
  function shiftMonth(month, delta) {
    var y = +month.slice(0, 4)
    var m = +month.slice(5, 7) + delta
    if (m < 1) { m = 12; y-- }
    if (m > 12) { m = 1; y++ }
    return ym(y, m)
  }
  // "2026-12-17" -> "Donnerstag, 17. Dezember" / "Thursday, 17 December" (no time zone math:
  // the server already speaks German local time).
  function dayLabel(d) {
    var y = +d.slice(0, 4), m = +d.slice(5, 7), day = +d.slice(8, 10)
    var wd = (new Date(Date.UTC(y, m - 1, day)).getUTCDay() + 6) % 7
    var names = lang === 'en'
      ? ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday']
      : ['Montag', 'Dienstag', 'Mittwoch', 'Donnerstag', 'Freitag', 'Samstag', 'Sonntag']
    return names[wd] + ', ' + day + (lang === 'en' ? ' ' : '. ') + T.months[m - 1] + ' ' + y
  }

  function load(month, autoAdvance) {
    slotsBox.textContent = T.loading
    var url = '/booking/slots?host=' + encodeURIComponent(state.host) + (month ? '&month=' + encodeURIComponent(month) : '')
    return fetch(url, { headers: { Accept: 'application/json' } })
      .then(function (r) {
        if (!r.ok) throw new Error(r.status)
        return r.json()
      })
      .then(function (data) {
        state.month = data.month
        state.first = data.first
        state.last = data.last
        state.days = data.days || {}
        // Late in the month there may be nothing left: jump to the next month once.
        if (autoAdvance && !Object.keys(state.days).length && data.month < data.last.slice(0, 7)) {
          return load(shiftMonth(data.month, 1), false)
        }
        render()
      })
      .catch(function () {
        cal.textContent = ''
        slotsBox.textContent = T.loadError
      })
  }

  function render() {
    var y = +state.month.slice(0, 4), m = +state.month.slice(5, 7)
    $('bk-month').textContent = T.months[m - 1] + ' ' + y
    $('bk-prev').disabled = state.month <= state.first.slice(0, 7)
    $('bk-next').disabled = state.month >= state.last.slice(0, 7)
    cal.textContent = ''
    T.weekdays.forEach(function (w) {
      cal.appendChild(el('span', 'cal-wd', w))
    })
    var firstWd = (new Date(Date.UTC(y, m - 1, 1)).getUTCDay() + 6) % 7
    var daysIn = new Date(Date.UTC(y, m, 0)).getUTCDate()
    for (var i = 0; i < firstWd; i++) cal.appendChild(el('span', 'cal-empty'))
    for (var d = 1; d <= daysIn; d++) {
      var key = state.month + '-' + pad(d)
      if (state.days[key]) {
        var b = el('button', 'cal-day' + (key === state.day ? ' is-selected' : ''), String(d))
        b.type = 'button'
        b.dataset.day = key
        b.setAttribute('aria-label', dayLabel(key))
        if (key === state.day) b.setAttribute('aria-pressed', 'true')
        cal.appendChild(b)
      } else {
        cal.appendChild(el('span', 'cal-off', String(d)))
      }
    }
    renderSlots()
  }

  function renderSlots() {
    slotsBox.textContent = ''
    if (!state.day || !state.days[state.day]) {
      slotsBox.appendChild(el('p', 'muted', Object.keys(state.days).length ? T.chooseDay : T.noSlots))
      return
    }
    slotsBox.appendChild(el('p', 'slots-title', dayLabel(state.day)))
    var list = el('div', 'slot-list')
    state.days[state.day].forEach(function (time) {
      var b = el('button', 'slot', time)
      b.type = 'button'
      b.dataset.time = time
      list.appendChild(b)
    })
    slotsBox.appendChild(list)
  }

  // Language of the call = which host's calendar is shown.
  langs.addEventListener('click', function (e) {
    var b = e.target.closest('.lang-opt')
    if (!b || b.classList.contains('is-selected')) return
    langs.querySelectorAll('.lang-opt').forEach(function (o) {
      o.classList.toggle('is-selected', o === b)
      o.setAttribute('aria-checked', String(o === b))
    })
    var hostChanged = b.dataset.host !== state.host
    state.host = b.dataset.host
    state.callLang = b.dataset.lang
    if (hostChanged) {
      state.day = null
      load(null, true)
    }
  })

  cal.addEventListener('click', function (e) {
    var b = e.target.closest('.cal-day')
    if (!b) return
    state.day = b.dataset.day
    render()
    slotsBox.scrollIntoView({ block: 'nearest', behavior: 'smooth' })
  })
  slotsBox.addEventListener('click', function (e) {
    var b = e.target.closest('.slot')
    if (!b) return
    state.start = state.day + 'T' + b.dataset.time
    var opt = langs.querySelector('.is-selected')
    $('bk-chosen').textContent = dayLabel(state.day) + ', ' + b.dataset.time + (lang === 'en' ? '' : ' Uhr') + ' · ' + opt.querySelector('strong').textContent
    errBox.hidden = true
    show(form)
    $('bk-name').focus()
  })
  $('bk-prev').addEventListener('click', function () {
    state.day = null
    load(shiftMonth(state.month, -1))
  })
  $('bk-next').addEventListener('click', function () {
    state.day = null
    load(shiftMonth(state.month, 1))
  })
  $('bk-change').addEventListener('click', function () {
    show(pick)
  })

  function fail(text) {
    errBox.textContent = text
    errBox.hidden = false
  }

  form.addEventListener('submit', function (e) {
    e.preventDefault()
    var f = form.elements
    ;['name', 'practice', 'email', 'phone', 'note', 'privacy'].forEach(function (n) {
      f[n].removeAttribute('aria-invalid')
    })
    var body = {
      host: state.host,
      call_lang: state.callLang,
      start: state.start,
      name: f.name.value,
      practice: f.practice.value,
      email: f.email.value,
      phone: f.phone.value,
      note: f.note.value,
      lang: lang,
      privacy: f.privacy.checked,
      website: f.website.value,
    }
    var submit = $('bk-submit')
    submit.disabled = true
    submit.textContent = T.sending
    fetch('/booking/bookings', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify(body),
    })
      .then(function (r) {
        return r.json().catch(function () { return {} }).then(function (data) {
          return { status: r.status, data: data }
        })
      })
      .then(function (res) {
        if (res.status === 201) {
          $('bk-when').textContent = res.data.when || $('bk-chosen').textContent
          show(done)
          done.scrollIntoView({ block: 'nearest' })
          return
        }
        if (res.status === 400 && res.data.fields) {
          res.data.fields.forEach(function (n) {
            if (n === 'start' || n === 'host' || n === 'call_lang') return
            if (f[n]) f[n].setAttribute('aria-invalid', 'true')
          })
          if (res.data.fields.indexOf('start') >= 0 || res.data.fields.indexOf('host') >= 0) {
            show(pick)
            return load(state.month)
          }
          return fail(T.invalid)
        }
        if (res.status === 409) {
          return load(state.month).then(function () {
            show(pick)
            slotsBox.insertBefore(el('p', 'bk-error', T.taken), slotsBox.firstChild)
          })
        }
        fail(res.status === 429 ? T.tooMany : T.failed)
      })
      .catch(function () {
        fail(T.failed)
      })
      .then(function () {
        submit.disabled = false
        submit.textContent = T.submit
      })
  })

  show(pick)
  load(null, true)
})()
