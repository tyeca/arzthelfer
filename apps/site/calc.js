// Cost calculator on the home page (#rechner). Prices come from data-*
// attributes that build.mjs fills from pricing.mjs, so nothing is hard-coded
// here. Same formula as estimate() in build.mjs.
;(function () {
  'use strict'
  var form = document.getElementById('rechner')
  if (!form) return
  var lang = form.dataset.lang || 'de-DE'
  var fee = Number(form.dataset.fee)
  var perMinute = Number(form.dataset.perMinute)
  var unit = form.dataset.minUnit || ''
  var money = new Intl.NumberFormat(lang, { style: 'currency', currency: 'EUR', minimumFractionDigits: 2, maximumFractionDigits: 2 })
  var num = new Intl.NumberFormat(lang, { maximumFractionDigits: 1 })
  var calls = document.getElementById('calc-calls')
  var minutes = document.getElementById('calc-minutes')
  var set = function (id, text) {
    document.getElementById(id).textContent = text
  }

  function update() {
    var c = Number(calls.value)
    var m = Number(minutes.value)
    var totalMinutes = Math.round(c * m)
    var usage = totalMinutes * perMinute
    var total = fee + usage
    set('calc-calls-out', num.format(c))
    set('calc-minutes-out', num.format(m) + ' ' + unit)
    set('calc-usage-detail', '(' + num.format(totalMinutes) + ' × ' + money.format(perMinute) + ')')
    set('calc-usage', money.format(usage))
    set('calc-total', money.format(total))
    set('calc-per-call', money.format(c > 0 ? total / c : 0))
  }

  form.addEventListener('input', update)
  form.addEventListener('submit', function (e) {
    e.preventDefault()
  })
  update()
})()
