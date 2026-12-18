// German (main language). Every language file must have the same keys:
// apps/site/site.test.mjs checks that. Text is trusted HTML written by us.
export default {
  lang: 'de',
  locale: 'de_DE',
  name: 'Deutsch',
  paths: { home: '/', imprint: '/impressum/', privacy: '/datenschutz/', booking: '/termin/' },
  meta: {
    title: 'Arzthelfer AI – der KI-Telefonassistent für Arztpraxen',
    description:
      'Arzthelfer AI ruft Patientinnen und Patienten an, erinnert an Termine, holt Bestätigungen ein und nimmt Absagen oder Verschiebungswünsche auf. Auf Deutsch, mit klarem KI-Hinweis, mit strukturiertem Ergebnis für Ihre Praxis.',
  },
  nav: {
    features: 'Leistungen',
    how: 'So funktioniert’s',
    security: 'Datenschutz',
    pricing: 'Tarife',
    faq: 'FAQ',
    cta: 'Demo anfragen',
    language: 'Sprache',
    menu: 'Menü',
  },
  hero: {
    badge: 'Pilotphase: Wir suchen die ersten Praxen',
    title: 'Ihre Praxis telefoniert.<br>Ihr Team hat den Kopf frei.',
    lead:
      'Arzthelfer AI ruft Ihre Patientinnen und Patienten an, erinnert an Termine, holt Bestätigungen ein und nimmt Absagen oder Verschiebungswünsche auf. Freundlich, auf Deutsch und mit klarem Hinweis, dass hier eine KI spricht. Ihre Praxis erhält ein sauberes Ergebnis statt einer Notiz auf dem Zettel.',
    primary: 'Demo anfragen',
    secondary: 'Tarife ansehen',
    points: ['Ausschließlich ausgehende Anrufe', 'Ihr Team behält die Entscheidung', 'Keine Audioaufzeichnung'],
  },
  mock: {
    label: 'Beispielgespräch (fiktiv)',
    status: 'Termin bestätigt',
    lines: [
      ['ai', 'Guten Tag, hier ist der digitale KI-Assistent der Praxis Dr. Sommer. Spreche ich mit Frau Becker?'],
      ['patient', 'Ja, am Apparat.'],
      ['ai', 'Ich rufe wegen Ihres Termins am Donnerstag um 9:30 Uhr an. Passt der Termin weiterhin?'],
      ['patient', 'Ja, ich komme.'],
      ['ai', 'Vielen Dank, ich habe Ihre Zusage notiert. Einen schönen Tag noch!'],
    ],
    result: 'Ergebnis für die Praxis',
    fields: [
      ['Anliegen', 'Terminerinnerung'],
      ['Ergebnis', 'Zusage'],
      ['Dauer', '0:48 min'],
    ],
  },
  features: {
    kicker: 'Leistungen',
    title: 'Was Arzthelfer AI für Ihre Praxis übernimmt',
    lead: 'Wiederkehrende Telefonate, die Zeit kosten und sich gut standardisieren lassen.',
    items: [
      ['bell', 'Terminerinnerung', 'Erinnert rechtzeitig an den Termin und fragt, ob er weiterhin passt. Das senkt die Zahl der verpassten Termine.'],
      ['check', 'Terminbestätigung', 'Holt eine klare Zu- oder Absage ein, damit Sie mit einem verlässlichen Kalender planen können.'],
      ['swap', 'Absage und Verschiebung', 'Nimmt Absagen und Verschiebungswünsche samt Wunschzeiten auf. Ihr Team vergibt den neuen Termin.'],
      ['phone', 'Rückrufbitte', 'Erkennt, wenn jemand mit der Praxis sprechen möchte, und legt eine Rückrufbitte mit Grund an.'],
      ['repeat', 'Erneuter Versuch', 'Nicht erreicht? Arzthelfer AI versucht es später erneut, nur innerhalb der Zeiten, die Sie festlegen.'],
      ['list', 'Strukturiertes Ergebnis', 'Jedes Gespräch endet mit einem klaren Status und einer kurzen Zusammenfassung in Ihrem Praxis-Dashboard.'],
    ],
  },
  how: {
    kicker: 'Ablauf',
    title: 'So funktioniert’s',
    steps: [
      ['Aufgabe anlegen', 'Ihr Team legt im Dashboard fest, wer wann aus welchem Grund angerufen wird. Eine Anbindung an Praxisverwaltungssysteme (PVS) ist geplant.'],
      ['KI ruft an', 'Arzthelfer AI ruft werktags zwischen 8 und 20 Uhr an, stellt sich als KI-Assistent vor und nennt Details erst, wenn die richtige Person am Telefon ist.'],
      ['Ergebnis erhalten', 'Zusage, Absage, Verschiebungswunsch oder Rückrufbitte: Das Ergebnis erscheint sofort und übersichtlich im Dashboard.'],
      ['Ihr Team entscheidet', 'Die KI ändert keine Termine selbst. Was mit dem Ergebnis passiert, entscheidet immer Ihre Praxis.'],
    ],
  },
  security: {
    kicker: 'Datenschutz und Sicherheit',
    title: 'Entwickelt für die Schweigepflicht',
    lead:
      'Gesundheitsdaten gehören zu den sensibelsten Daten überhaupt. Deshalb sind Datenschutz und Sicherheit bei Arzthelfer AI keine Zusatzfunktion, sondern Grundlage der Architektur.',
    items: [
      ['Anruf nur mit Einwilligung', 'Angerufen wird nur, wer der Praxis die Einwilligung zu Anrufen gegeben hat. Werbeanrufe gibt es nicht.'],
      ['Transparent als KI', 'Der Assistent sagt zu Beginn jedes Gesprächs, dass er eine KI ist, so wie es der EU AI Act verlangt.'],
      ['Identität vor Details', 'Termindetails nennt die KI erst, wenn die angerufene Person bestätigt hat, dass sie gemeint ist. Auf Anrufbeantworter wird nichts gesprochen.'],
      ['Keine Audioaufzeichnung', 'Gespräche werden nicht als Audio gespeichert. Gespeichert werden nur Ergebnis und Gesprächsprotokoll in Textform, mit Löschfristen.'],
      ['Getrennt und verschlüsselt', 'Die Daten jeder Praxis sind auf Datenbankebene voneinander getrennt. Patientendaten werden verschlüsselt gespeichert und übertragen.'],
      ['Keine medizinische Beratung', 'Die KI stellt keine Diagnosen und gibt keine medizinischen Einschätzungen. Bei solchen Fragen verweist sie an die Praxis.'],
    ],
    note:
      '<strong>Offen gesagt:</strong> Arzthelfer AI befindet sich in der Pilotphase. Wir schließen mit jeder Praxis einen Auftragsverarbeitungsvertrag nach Art. 28 DSGVO, arbeiten auf Hosting in Deutschland hin und bereiten die Prüfung nach BSI C5 vor. Siegel oder Zertifikate, die wir noch nicht haben, nennen wir nicht.',
  },
  pricing: {
    kicker: 'Tarife',
    title: 'Ein fairer Preis: Grundgebühr plus Minuten',
    lead: 'Sie zahlen eine feste monatliche Grundgebühr für die Plattform und nur die Gesprächsminuten, die tatsächlich telefoniert werden. Kleine Praxen zahlen wenig, große entsprechend ihrer Nutzung.',
    month: '/ Monat',
    perMinute: '/ Minute',
    planName: 'Plattform',
    planFor: 'Für jede Praxis',
    plus: 'zzgl.',
    minutesLabel: 'Gesprächsminuten nach Verbrauch',
    features: ['Alle Anrufarten: Erinnerung, Bestätigung, Absage, Rückruf', 'Praxis-Dashboard mit Ergebnissen und Gesprächsprotokoll', 'Eigenes monatliches Kostenlimit', 'Anrufzeiten frei einstellbar', 'Support per E-Mail'],
    choose: 'Demo anfragen',
    mvz: ['MVZ und mehrere Standorte?', 'Für Praxisverbünde und MVZ erstellen wir ein individuelles Angebot.'],
    calc: {
      title: 'Kostenrechner',
      lead: 'Schätzen Sie Ihre monatlichen Kosten.',
      calls: 'Anrufe pro Monat',
      minutes: 'Durchschnittliche Dauer pro Anruf',
      minutesUnit: 'Min.',
      fee: 'Grundgebühr',
      usage: 'Gesprächsminuten',
      total: 'Gesamt pro Monat (netto)',
      perCall: 'Kosten pro Anruf',
    },
    protection: ['Kostenschutz', 'Sie legen ein monatliches Limit fest. Ist es erreicht, pausieren die Anrufe, bis Sie zustimmen. Keine Überraschungen auf der Rechnung.'],
    footnote: 'Alle Preise netto zzgl. gesetzlicher Umsatzsteuer. Abrechnung nach tatsächlich geführten Gesprächsminuten. Der Rechner liefert eine unverbindliche Schätzung.',
  },
  faq: {
    kicker: 'FAQ',
    title: 'Häufige Fragen',
    items: [
      ['Merken die Patientinnen und Patienten, dass eine KI anruft?', 'Ja. Der Assistent stellt sich zu Beginn jedes Gesprächs als KI-Assistent Ihrer Praxis vor. Das ist uns wichtig und gesetzlich vorgeschrieben.'],
      ['In welcher Sprache wird telefoniert?', 'Derzeit auf Deutsch. Weitere Sprachen für Patientinnen und Patienten sind in Planung.'],
      ['Trägt die KI Termine selbst in unser System ein?', 'Nein. Die KI nimmt Wünsche auf, Ihr Team entscheidet und trägt ein. Eine Anbindung an gängige PVS ist geplant, auch dann bleibt die Entscheidung bei Ihnen.'],
      ['Was passiert bei medizinischen Fragen oder in Notfällen?', 'Die KI gibt keine medizinischen Auskünfte. Sie verweist an die Praxis, legt bei Bedarf eine Rückrufbitte an und nennt in Notfällen die 112.'],
      ['Wann ruft Arzthelfer AI an?', 'Nur innerhalb der Zeiten, die Sie festlegen, standardmäßig werktags von 8 bis 20 Uhr. Sonntags und nachts wird nicht angerufen.'],
      ['Ab wann kann unsere Praxis starten?', 'Wir sind in der Pilotphase und nehmen gerade die ersten Praxen auf. Fragen Sie eine Demo an, wir melden uns persönlich.'],
    ],
  },
  contact: {
    kicker: 'Kontakt',
    title: 'Lernen Sie Arzthelfer AI kennen',
    lead: 'In einem kostenlosen Gespräch von 30 Minuten zeigen wir Ihnen, wie ein Anruf klingt und wie die Ergebnisse im Dashboard aussehen. Wählen Sie einfach einen freien Termin.',
    button: 'Termin buchen',
    mail: 'Lieber per E-Mail',
    subject: 'Demo-Anfrage Arzthelfer AI',
    body: 'Guten Tag,\n\nwir interessieren uns für eine Demo von Arzthelfer AI.\n\nPraxis:\nFachrichtung:\nOrt:\nTelefon für Rückfragen:\nGewünschter Termin:\n\nViele Grüße',
    hint: 'Bitte senden Sie uns keine Patientendaten per E-Mail.',
    list: ['Name und Fachrichtung Ihrer Praxis', 'Ungefähre Zahl der Anrufe pro Woche', 'Wann wir Sie gut erreichen'],
    listTitle: 'Hilfreich für uns:',
  },
  footer: {
    tagline: 'Der KI-Telefonassistent für Arztpraxen in Deutschland.',
    imprint: 'Impressum',
    privacy: 'Datenschutz',
    rights: 'Alle Rechte vorbehalten.',
  },
  imprint: {
    title: 'Impressum',
    html: `
<p class="stub">Platzhalter: Diese Angaben werden vor dem offiziellen Start vervollständigt.</p>
<h2>Angaben gemäß § 5 DDG</h2>
<p>[Firmenname, Rechtsform]<br>[Straße und Hausnummer]<br>[PLZ Ort]<br>Deutschland</p>
<h2>Vertreten durch</h2>
<p>[Name der vertretungsberechtigten Person]</p>
<h2>Kontakt</h2>
<p>E-Mail: <a href="mailto:{{email}}">{{email}}</a><br>Telefon: [Telefonnummer]</p>
<h2>Registereintrag</h2>
<p>[Registergericht, Registernummer]</p>
<h2>Umsatzsteuer-ID</h2>
<p>[USt-IdNr. gemäß § 27a UStG]</p>
<h2>Verantwortlich für den Inhalt nach § 18 Abs. 2 MStV</h2>
<p>[Name, Anschrift]</p>`,
  },
  privacy: {
    title: 'Datenschutzerklärung',
    html: `
<p class="stub">Platzhalter: Die vollständige Datenschutzerklärung wird vor dem offiziellen Start ergänzt und rechtlich geprüft.</p>
<h2>1. Verantwortlicher</h2>
<p>[Firmenname, Anschrift, E-Mail: <a href="mailto:{{email}}">{{email}}</a>]</p>
<h2>2. Diese Website</h2>
<p>Diese Website setzt keine Cookies, verwendet keine Analyse- oder Trackingdienste und lädt keine Inhalte von Drittanbietern (keine externen Schriften, Karten oder Videos).</p>
<h2>3. Server-Logdateien</h2>
<p>Beim Aufruf der Website verarbeitet unser Server technisch notwendige Daten (IP-Adresse, Datum und Uhrzeit, aufgerufene Seite, Browserkennung), um die Website sicher auszuliefern und Angriffe abzuwehren. Rechtsgrundlage ist Art. 6 Abs. 1 lit. f DSGVO. [Speicherdauer und Hosting-Anbieter werden ergänzt.]</p>
<h2>4. Kontakt per E-Mail</h2>
<p>Wenn Sie uns schreiben, verarbeiten wir Ihre Angaben, um Ihre Anfrage zu beantworten (Art. 6 Abs. 1 lit. b DSGVO). Bitte senden Sie uns keine Patientendaten per E-Mail.</p>
<h2>5. Terminbuchung</h2>
<p>Wenn Sie über diese Website einen Termin buchen, verarbeiten wir Name, Praxis, E-Mail-Adresse, optional Telefonnummer und Nachricht sowie den gewählten Termin, um das Gespräch zu vereinbaren und durchzuführen (Art. 6 Abs. 1 lit. b DSGVO). Die Buchung wird auf unserem eigenen Server gespeichert, nicht bei einem externen Terminanbieter, und 30 Tage nach dem Termin automatisch gelöscht. Sie erhalten eine Bestätigung per E-Mail.</p>
<h2>6. Ihre Rechte</h2>
<p>Sie haben das Recht auf Auskunft, Berichtigung, Löschung, Einschränkung der Verarbeitung, Datenübertragbarkeit und Widerspruch sowie das Recht auf Beschwerde bei einer Datenschutz-Aufsichtsbehörde.</p>`,
  },
  booking: {
    title: 'Termin buchen · Arzthelfer AI',
    description: 'Buchen Sie ein kostenloses, unverbindliches Kennenlerngespräch mit Arzthelfer AI. 30 Minuten per Video.',
    heading: 'Termin buchen',
    sub: 'Wählen Sie einen passenden Termin für ein Gespräch mit uns. Wir zeigen Ihnen Arzthelfer AI und beantworten Ihre Fragen.',
    team: 'Ihr Gespräch mit unserem Team',
    callLang: 'Sprache des Gesprächs',
    callLangHint: 'Wählen Sie die Sprache, in der wir sprechen.',
    langNames: { de: 'Deutsch', en: 'Englisch', ru: 'Russisch' },
    event: 'Kostenloses Kennenlerngespräch',
    duration: '30 Min.',
    video: 'Videogespräch, den Link erhalten Sie per E-Mail',
    introTitle: 'Arzthelfer AI unverbindlich kennenlernen',
    intro: [
      'Wir sprechen darüber, wie viel Zeit Ihr Team heute mit Terminerinnerungen, Bestätigungen, Absagen und Rückrufen am Telefon verbringt und wo es am meisten hakt.',
      'Wir zeigen Ihnen live, wie ein Anruf von Arzthelfer AI klingt und wie die Ergebnisse im Dashboard ankommen. Danach erhalten Sie eine ehrliche Einschätzung, welche Anrufe sich in Ihrer Praxis sinnvoll automatisieren lassen und welche besser bei Ihrem Team bleiben.',
      'Das Gespräch ist kostenlos und unverbindlich. Vorbereiten müssen Sie nichts.',
    ],
    introCta: 'Wählen Sie einfach rechts einen freien Termin.',
    pickDate: 'Datum und Uhrzeit wählen',
    prev: 'Vorheriger Monat',
    next: 'Nächster Monat',
    weekdays: ['Mo', 'Di', 'Mi', 'Do', 'Fr', 'Sa', 'So'],
    months: ['Januar', 'Februar', 'März', 'April', 'Mai', 'Juni', 'Juli', 'August', 'September', 'Oktober', 'November', 'Dezember'],
    timezone: 'Alle Zeiten in deutscher Zeit (Europe/Berlin)',
    chooseDay: 'Bitte wählen Sie einen Tag.',
    noSlots: 'An diesem Tag ist leider kein Termin frei.',
    loading: 'Freie Termine werden geladen …',
    loadError: 'Die freien Termine konnten nicht geladen werden. Bitte versuchen Sie es später erneut oder schreiben Sie uns.',
    formTitle: 'Ihre Angaben',
    change: 'Ändern',
    name: 'Ihr Name',
    practice: 'Praxis',
    email: 'E-Mail',
    phone: 'Telefon (optional)',
    note: 'Möchten Sie uns vorab etwas mitteilen? (optional)',
    notePlaceholder: 'z. B. Fachrichtung, ungefähre Zahl der Anrufe pro Woche',
    privacy: 'Ich bin einverstanden, dass meine Angaben zur Vereinbarung und Durchführung des Termins verarbeitet werden. Details in der <a href="{{privacy}}">Datenschutzerklärung</a>.',
    noPatientData: 'Bitte geben Sie keine Patientendaten ein.',
    submit: 'Termin verbindlich buchen',
    sending: 'Wird gebucht …',
    invalid: 'Bitte prüfen Sie die markierten Felder.',
    taken: 'Dieser Termin wurde gerade vergeben. Bitte wählen Sie einen anderen.',
    tooMany: 'Zu viele Versuche. Bitte versuchen Sie es später erneut.',
    failed: 'Die Buchung hat leider nicht geklappt. Bitte versuchen Sie es erneut oder schreiben Sie uns.',
    doneTitle: 'Ihr Termin ist gebucht',
    doneText: 'Sie erhalten gleich eine Bestätigung per E-Mail mit Kalendereintrag. Den Link zum Videogespräch senden wir Ihnen vor dem Termin.',
    back: 'Zur Startseite',
    noscript: 'Für die Terminauswahl wird JavaScript benötigt. Schreiben Sie uns alternativ eine E-Mail:',
  },
  notFound: { title: 'Seite nicht gefunden', text: 'Diese Seite gibt es leider nicht.', back: 'Zur Startseite' },
}
