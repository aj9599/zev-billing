import { createContext, useContext, useState, ReactNode } from 'react';

export type TranslationKey = string;
export type Translations = Record<TranslationKey, string>;
export type Language = 'en' | 'de';

// Each language is its own chunk: the app only downloads the one in use.
// main.tsx loads the saved language before the first render, so t() can
// stay synchronous.
const loaders: Record<Language, () => Promise<Translations>> = {
  en: () => import('./translations/en').then(m => m.en),
  de: () => import('./translations/de').then(m => m.de),
};
const loaded: Partial<Record<Language, Translations>> = {};

export function savedLanguage(): Language {
  const saved = localStorage.getItem('language');
  return saved === 'en' || saved === 'de' ? saved : 'en';
}

export async function loadLanguage(lang: Language): Promise<Translations> {
  if (!loaded[lang]) loaded[lang] = await loaders[lang]();
  return loaded[lang]!;
}

interface I18nContextType {
  language: Language;
  setLanguage: (lang: Language) => void;
  t: (key: TranslationKey) => string;
}

const I18nContext = createContext<I18nContextType | undefined>(undefined);

export function I18nProvider({ children }: { children: ReactNode }) {
  const [language, setLanguageState] = useState<Language>(savedLanguage);
  const dict = loaded[language] ?? {};

  const t = (key: TranslationKey): string => dict[key] || key;

  const setLanguage = (lang: Language) => {
    localStorage.setItem('language', lang);
    loadLanguage(lang).then(() => setLanguageState(lang));
  };

  return (
    <I18nContext.Provider value={{ language, setLanguage, t }}>
      {children}
    </I18nContext.Provider>
  );
}

export function useTranslation() {
  const context = useContext(I18nContext);
  if (!context) {
    throw new Error('useTranslation must be used within I18nProvider');
  }
  return context;
}
