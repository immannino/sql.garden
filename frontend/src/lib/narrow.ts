/** A phone-sized window. Matches the `max-width` media queries in the styles. */
export const NARROW = typeof window !== 'undefined' && !!window.matchMedia?.('(max-width: 700px)').matches
