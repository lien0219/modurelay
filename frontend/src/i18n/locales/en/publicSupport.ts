export default {
  title: 'Help & support',
  replyNotification: 'Support has replied. Click to view the conversation.',
  description: 'Find an answer or contact the site team.',
  search: 'Search common questions',
  faqTitle: 'Common questions',
  matches: '{count} matching question | {count} matching questions',
  noMatches: 'No matching questions. Try another keyword or use the support options below.',
  documentation: 'Read documentation',
  modelPlaza: 'Model Plaza',
  openAiBase: 'OpenAI-compatible Base URL',
  pricingUnavailable: 'There is no model pricing page available from here.',
  contactTitle: 'Still need help?',
  noContact: 'This site has not configured a contact method for signed-out visitors.',
  telegram: 'Contact via Telegram',
  ticket: 'Submit a ticket',
  loginForTicket: 'Sign in to submit a ticket',
  quietMode: 'Do not disturb',
  quietModeHint: 'Stops automatic patrols and speech bubbles. You can still drag the mascot.',
  mascotSpeech: {
    stretch: 'Time for a stretch.',
    view: 'Nice view from here.',
    back: 'Back from my little walk.',
    rest: 'A little breather.'
  },
  faq: {
    apiKey: {
      question: 'How do I create an API key?',
      answer: 'Sign in, open API Keys in the console, and create a key. Only enter it in the client that calls the API. Never paste a full key into a support message or ticket.',
      keywords: 'API key apikey token credential create generate secret sk'
    },
    baseUrl: {
      question: 'Where do I find the Base URL?',
      answer: 'Use the API endpoint provided by this site as the Base URL. Follow the integration documentation for your client so you do not repeat the version path.',
      keywords: 'endpoint base url baseurl api_base_url api host domain v1 client SDK integration'
    },
    pricing: {
      question: 'Where can I see models and pricing?',
      answer: 'Open Model Plaza for the available models and their listed prices. Use that page as the source for current pricing.',
      keywords: 'model pricing cost rate price catalog list fee billing'
    },
    access: {
      question: 'What if I cannot sign in or receive a code?',
      answer: 'Check that your account or email is correct. If an email code has not arrived, check your spam folder and retry after the countdown. If you still cannot sign in, use a public contact method listed below. Do not share passwords or verification codes.',
      keywords: 'login register verify otp email password reset verification code unable access'
    },
    payment: {
      question: 'What if my top-up is missing or I have an order issue?',
      answer: 'Sign in and check the order status. If you still need help, submit a ticket with the order number so support can look it up. Do not include payment credentials or full keys.',
      keywords: 'payment recharge top up refund order balance credit billing missing'
    }
  }
}
