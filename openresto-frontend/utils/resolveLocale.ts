import { Platform } from "react-native";
import { getLocales } from "expo-localization";
import { StorageService } from "@/services/storage";
import {
  DEFAULT_LOCALE,
  isSupportedLocale,
  LOCALE_DIRECTIONS,
  type SupportedLocale,
} from "@/constants/locales";

export const LOCALE_STORAGE_KEY = "openresto.locale";

/**
 * The phone's own language, off web only, and only when this app ships it.
 *
 * @see [LocaleContext.native.test.tsx](../tests/context/LocaleContext.native.test.tsx) — pins
 * that a device set to a shipped language wins over the brand default, and that a device set
 * to one this app does not ship falls through to it.
 */
function deviceLocale(): SupportedLocale | undefined {
  if (Platform.OS === "web") return undefined;
  const languageCode = getLocales()[0]?.languageCode;
  return isSupportedLocale(languageCode) ? languageCode : undefined;
}

/** Persist language choices for native and direct admin visits, not new guest documents. */
export function shouldPersistLocale(): boolean {
  return (
    Platform.OS !== "web" ||
    (typeof window !== "undefined" && /^\/admin(?:\/|$)/.test(window.location.pathname))
  );
}

/** Resolve the same locale for preloading and the mounted provider. */
export function resolveLocale(
  brandDefaultLocale: string | undefined,
  persist = shouldPersistLocale()
): SupportedLocale {
  if (persist) {
    const stored = StorageService.getItem(LOCALE_STORAGE_KEY);
    if (isSupportedLocale(stored)) return stored;
  }
  return (
    deviceLocale() ?? (isSupportedLocale(brandDefaultLocale) ? brandDefaultLocale : DEFAULT_LOCALE)
  );
}

/** Keep web language metadata aligned with the resolved application locale. */
export function applyDocumentLocale(locale: SupportedLocale): void {
  /* istanbul ignore else -- native has no document */
  if (typeof document !== "undefined") {
    document.documentElement.lang = locale;
    document.documentElement.dir = LOCALE_DIRECTIONS[locale];
  }
}
