// Prices of the website in ONE place (net, EUR, without VAT).
// Change a number here, rebuild the site, and every language, the price box
// and the cost calculator use it.
export default {
  platformFee: 199, // € per month per practice, platform + dashboard
  perMinute: 0.2, // € per started call minute, billed by actual usage
  calculator: {
    calls: { min: 50, max: 5000, step: 50, default: 400 }, // calls per month
    minutes: { min: 1, max: 5, step: 0.5, default: 2 }, // average minutes per call
  },
}
