/**
 * Single home for hardcoded default/fallback UI copy that is deliberately NOT run through
 * i18next. The home hero/highlights/locations fallbacks this file used to hold moved to
 * `locales/*.json` (`restaurant.home.*`) in #372 — that extraction is the proof the i18n
 * pipeline works end to end, so a duplicated pair of literal strings is no longer the
 * drift-guard for those; `tests/i18n/parity.test.ts` is.
 *
 * What's left is `loadingMessage`: `LoadingScreen` renders before `/api/brand` resolves, so
 * before any locale is known. Native keeps the existing English fallback; the initial
 * web loading screen omits this copy until the restaurant locale is resolved.
 */
export const DEFAULT_COPY = {
  loadingMessage: "Preparing your table...",
} as const;
