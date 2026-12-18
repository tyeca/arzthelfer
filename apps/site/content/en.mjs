// English. Same keys as de.mjs (checked by apps/site/site.test.mjs).
export default {
  lang: 'en',
  locale: 'en_GB',
  name: 'English',
  paths: { home: '/en/', imprint: '/en/imprint/', privacy: '/en/privacy/', booking: '/en/book/' },
  meta: {
    title: 'Arzthelfer AI – the AI phone assistant for medical practices',
    description:
      'Arzthelfer AI calls patients, reminds them of appointments, collects confirmations and records cancellations or rescheduling requests. In German, clearly disclosed as AI, with a structured result for your practice.',
  },
  nav: {
    features: 'Features',
    how: 'How it works',
    security: 'Data protection',
    pricing: 'Pricing',
    faq: 'FAQ',
    cta: 'Request a demo',
    language: 'Language',
    menu: 'Menu',
  },
  hero: {
    badge: 'Pilot phase: we are looking for our first practices',
    title: 'Your practice makes the calls.<br>Your team stays focused.',
    lead:
      'Arzthelfer AI calls your patients, reminds them of appointments, collects confirmations and records cancellations or rescheduling requests. Friendly, in German, and always clear that an AI is speaking. Your practice gets a clean result instead of a sticky note.',
    primary: 'Request a demo',
    secondary: 'See pricing',
    points: ['Outbound calls only', 'Your team keeps the final say', 'No audio recordings'],
  },
  mock: {
    label: 'Sample call (fictitious, translated)',
    status: 'Appointment confirmed',
    lines: [
      ['ai', 'Good afternoon, this is the digital AI assistant of Dr. Sommer’s practice. Am I speaking with Ms. Becker?'],
      ['patient', 'Yes, speaking.'],
      ['ai', 'I’m calling about your appointment on Thursday at 9:30. Does that time still work for you?'],
      ['patient', 'Yes, I’ll be there.'],
      ['ai', 'Thank you, I’ve noted your confirmation. Have a nice day!'],
    ],
    result: 'Result for the practice',
    fields: [
      ['Purpose', 'Appointment reminder'],
      ['Outcome', 'Confirmed'],
      ['Duration', '0:48 min'],
    ],
  },
  features: {
    kicker: 'Features',
    title: 'What Arzthelfer AI takes off your hands',
    lead: 'Recurring calls that take time and follow a clear pattern.',
    items: [
      ['bell', 'Appointment reminders', 'Reminds patients of their appointment in good time and asks whether it still works, reducing missed appointments.'],
      ['check', 'Confirmations', 'Collects a clear yes or no, so you can plan with a reliable schedule.'],
      ['swap', 'Cancellations and rescheduling', 'Records cancellations and rescheduling requests including preferred times. Your team assigns the new slot.'],
      ['phone', 'Callback requests', 'Recognises when someone wants to talk to the practice and creates a callback request with the reason.'],
      ['repeat', 'Retries', 'Nobody answered? Arzthelfer AI tries again later, only within the hours you define.'],
      ['list', 'Structured results', 'Every call ends with a clear status and a short summary in your practice dashboard.'],
    ],
  },
  how: {
    kicker: 'Process',
    title: 'How it works',
    steps: [
      ['Create a task', 'Your team defines in the dashboard who is called, when and why. Integration with practice management systems (PVS) is planned.'],
      ['The AI calls', 'Arzthelfer AI calls on weekdays between 8 am and 8 pm, introduces itself as an AI assistant and shares details only once the right person is on the line.'],
      ['Get the result', 'Confirmed, cancelled, rescheduling request or callback: the result appears instantly and clearly in the dashboard.'],
      ['Your team decides', 'The AI never changes appointments on its own. Your practice always decides what happens next.'],
    ],
  },
  security: {
    kicker: 'Data protection and security',
    title: 'Built for medical confidentiality',
    lead:
      'Health data is among the most sensitive data there is. That is why data protection and security are not an add-on at Arzthelfer AI but the foundation of its architecture.',
    items: [
      ['Calls only with consent', 'We only call patients who have agreed to be called by the practice. No marketing calls, ever.'],
      ['Transparent as AI', 'The assistant states at the start of every call that it is an AI, as required by the EU AI Act.'],
      ['Identity before details', 'The AI shares appointment details only after the person confirms they are the patient. Nothing is left on voicemail.'],
      ['No audio recordings', 'Calls are not stored as audio. Only the outcome and a text transcript are kept, with deletion periods.'],
      ['Separated and encrypted', 'Each practice’s data is separated at database level. Patient data is encrypted at rest and in transit.'],
      ['No medical advice', 'The AI does not diagnose or give medical assessments. For such questions it refers patients to the practice.'],
    ],
    note:
      '<strong>To be clear:</strong> Arzthelfer AI is in its pilot phase. We sign a data processing agreement under Art. 28 GDPR with every practice, are moving towards hosting in Germany and are preparing for the BSI C5 audit. We do not display seals or certificates we do not yet hold.',
  },
  pricing: {
    kicker: 'Pricing',
    title: 'One fair price: base fee plus minutes',
    lead: 'You pay a fixed monthly base fee for the platform and only the call minutes actually used. Small practices pay little, larger ones according to their usage.',
    month: '/ month',
    perMinute: '/ minute',
    planName: 'Platform',
    planFor: 'For every practice',
    plus: 'plus',
    minutesLabel: 'call minutes by usage',
    features: ['All call types: reminder, confirmation, cancellation, callback', 'Practice dashboard with results and transcripts', 'Your own monthly cost limit', 'Freely configurable calling hours', 'Email support'],
    choose: 'Request a demo',
    mvz: ['Medical care centre or multiple sites?', 'For practice networks and medical care centres (MVZ) we prepare an individual offer.'],
    calc: {
      title: 'Cost calculator',
      lead: 'Estimate your monthly costs.',
      calls: 'Calls per month',
      minutes: 'Average duration per call',
      minutesUnit: 'min',
      fee: 'Base fee',
      usage: 'Call minutes',
      total: 'Total per month (net)',
      perCall: 'Cost per call',
    },
    protection: ['Cost protection', 'You set a monthly limit. Once it is reached, calls pause until you approve more. No surprises on your invoice.'],
    footnote: 'All prices are net, plus statutory VAT. Billed by call minutes actually used. The calculator gives a non-binding estimate.',
  },
  faq: {
    kicker: 'FAQ',
    title: 'Frequently asked questions',
    items: [
      ['Do patients know that an AI is calling?', 'Yes. The assistant introduces itself as your practice’s AI assistant at the start of every call. That matters to us and is required by law.'],
      ['Which language are the calls in?', 'Currently German. More languages for patients are planned.'],
      ['Does the AI enter appointments into our system?', 'No. The AI records requests, your team decides and enters them. Integration with common practice management systems is planned, and even then the decision stays with you.'],
      ['What about medical questions or emergencies?', 'The AI gives no medical information. It refers patients to the practice, creates a callback request when needed and tells callers to dial 112 in an emergency.'],
      ['When does Arzthelfer AI call?', 'Only within the hours you set, by default on weekdays from 8 am to 8 pm. No calls on Sundays or at night.'],
      ['When can our practice start?', 'We are in the pilot phase and onboarding our first practices now. Request a demo and we will get back to you personally.'],
    ],
  },
  contact: {
    kicker: 'Contact',
    title: 'Get to know Arzthelfer AI',
    lead: 'In a free 30-minute call we show you how a call sounds and what the results look like in the dashboard. Just pick a free slot.',
    button: 'Book a call',
    mail: 'Prefer email',
    subject: 'Demo request Arzthelfer AI',
    body: 'Hello,\n\nwe are interested in a demo of Arzthelfer AI.\n\nPractice:\nSpecialty:\nCity:\nPhone for questions:\nPreferred date:\n\nBest regards',
    hint: 'Please do not send us any patient data by email.',
    list: ['Name and specialty of your practice', 'Approximate number of calls per week', 'When we can best reach you'],
    listTitle: 'Helpful for us:',
  },
  footer: {
    tagline: 'The AI phone assistant for medical practices in Germany.',
    imprint: 'Imprint',
    privacy: 'Privacy',
    rights: 'All rights reserved.',
  },
  imprint: {
    title: 'Imprint',
    html: `
<p class="stub">Placeholder: these details will be completed before the official launch. The German version is legally binding.</p>
<h2>Information pursuant to § 5 DDG</h2>
<p>[Company name, legal form]<br>[Street and number]<br>[Postcode, city]<br>Germany</p>
<h2>Represented by</h2>
<p>[Name of authorised representative]</p>
<h2>Contact</h2>
<p>Email: <a href="mailto:{{email}}">{{email}}</a><br>Phone: [phone number]</p>
<h2>Commercial register</h2>
<p>[Register court, registration number]</p>
<h2>VAT ID</h2>
<p>[VAT identification number under § 27a UStG]</p>`,
  },
  privacy: {
    title: 'Privacy policy',
    html: `
<p class="stub">Placeholder: the full privacy policy will be added and legally reviewed before the official launch. The German version is legally binding.</p>
<h2>1. Controller</h2>
<p>[Company name, address, email: <a href="mailto:{{email}}">{{email}}</a>]</p>
<h2>2. This website</h2>
<p>This website sets no cookies, uses no analytics or tracking services and loads no third-party content (no external fonts, maps or videos).</p>
<h2>3. Server log files</h2>
<p>When you visit the website, our server processes technically necessary data (IP address, date and time, requested page, browser identifier) to deliver the website securely and fend off attacks. Legal basis: Art. 6(1)(f) GDPR. [Retention period and hosting provider to be added.]</p>
<h2>4. Contact by email</h2>
<p>If you write to us, we process your details to answer your request (Art. 6(1)(b) GDPR). Please do not send us any patient data by email.</p>
<h2>5. Booking a call</h2>
<p>When you book a call on this website, we process your name, practice, email address, optionally your phone number and message, and the chosen time to arrange and hold the call (Art. 6(1)(b) GDPR). The booking is stored on our own server, not with an external scheduling provider, and deleted automatically 30 days after the appointment. You receive a confirmation by email.</p>
<h2>6. Your rights</h2>
<p>You have the right of access, rectification, erasure, restriction of processing, data portability and objection, and the right to lodge a complaint with a data protection supervisory authority.</p>`,
  },
  booking: {
    title: 'Book a call · Arzthelfer AI',
    description: 'Book a free, no-obligation intro call with Arzthelfer AI. 30 minutes by video.',
    heading: 'Book a call',
    sub: 'Pick a time that suits you for a call with us. We will show you Arzthelfer AI and answer your questions.',
    team: 'Your call with our team',
    callLang: 'Language of the call',
    callLangHint: 'Choose the language we speak in.',
    langNames: { de: 'German', en: 'English', ru: 'Russian' },
    event: 'Free intro call',
    duration: '30 min',
    video: 'Video call, you will receive the link by email',
    introTitle: 'Get to know Arzthelfer AI, no strings attached',
    intro: [
      'We talk about how much time your team spends on the phone with appointment reminders, confirmations, cancellations and callbacks, and where it hurts most.',
      'We show you live how a call by Arzthelfer AI sounds and how the results arrive in the dashboard. Afterwards you get an honest assessment of which calls make sense to automate in your practice and which are better left with your team.',
      'The call is free and without obligation. No preparation needed.',
    ],
    introCta: 'Simply pick a free slot on the right.',
    pickDate: 'Select a date and time',
    prev: 'Previous month',
    next: 'Next month',
    weekdays: ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'],
    months: ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'],
    timezone: 'All times in German time (Europe/Berlin)',
    chooseDay: 'Please choose a day.',
    noSlots: 'Unfortunately there are no free slots on this day.',
    loading: 'Loading free slots …',
    loadError: 'The free slots could not be loaded. Please try again later or write to us.',
    formTitle: 'Your details',
    change: 'Change',
    name: 'Your name',
    practice: 'Practice',
    email: 'Email',
    phone: 'Phone (optional)',
    note: 'Anything you would like to tell us in advance? (optional)',
    notePlaceholder: 'e.g. specialty, approximate number of calls per week',
    privacy: 'I agree that my details are processed to arrange and hold the appointment. Details in the <a href="{{privacy}}">privacy policy</a>.',
    noPatientData: 'Please do not enter any patient data.',
    submit: 'Confirm booking',
    sending: 'Booking …',
    invalid: 'Please check the highlighted fields.',
    taken: 'This slot was just taken. Please choose another one.',
    tooMany: 'Too many attempts. Please try again later.',
    failed: 'The booking did not work. Please try again or write to us.',
    doneTitle: 'Your call is booked',
    doneText: 'You will shortly receive a confirmation email with a calendar entry. We will send you the link to the video call before the appointment.',
    back: 'Back to the home page',
    noscript: 'Choosing a time requires JavaScript. Alternatively, send us an email:',
  },
  notFound: { title: 'Page not found', text: 'Sorry, this page does not exist.', back: 'Back to the home page' },
}
