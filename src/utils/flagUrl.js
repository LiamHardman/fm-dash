/** The URL of the flag for a country code such as "es" or "gb-eng", or null without one. */
export const getFlagUrl = (code) =>
  code ? `https://flagcdn.com/w80/${code.toLowerCase()}.png` : null
