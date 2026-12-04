/** The interface language of a demo generated in language (fr, en or de, GLD-083). */
export function demoLocale (language: string): 'fr-CH' | 'de-CH' | 'en' {
  if (language === 'en') {
    return 'en'
  }
  return language === 'de' ? 'de-CH' : 'fr-CH'
}
