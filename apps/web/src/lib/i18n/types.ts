export type Locale = "id" | "en";

export type BilingualEntry = {
  id: string;
  en: string;
};

export type TranslationDict = Record<string, BilingualEntry>;
export type TranslationParams = Record<string, string | number>;
