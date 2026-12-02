'use client';

// The only model this recipe runs. The server also defaults to it.
export const TRANSLATE_MODEL = 'gemini-4-live-translate' as const;

// Vendor allow-list for translate_to. Region-tagged codes such as es-ES or
// en-US fail mid-stream, so only these are offered.
export const TRANSLATE_TO_OPTIONS = [
  { code: 'es', label: 'Spanish' },
  { code: 'fr', label: 'French' },
  { code: 'ja', label: 'Japanese' },
  { code: 'pt', label: 'Portuguese' },
  { code: 'pt-BR', label: 'Portuguese (Brazil)' },
  { code: 'pt-PT', label: 'Portuguese (Portugal)' },
  { code: 'zh', label: 'Chinese' },
  { code: 'zh-CN', label: 'Chinese (zh-CN)' },
  { code: 'zh-Hans', label: 'Chinese (Simplified)' },
  { code: 'cmn', label: 'Mandarin (cmn)' },
  { code: 'ko', label: 'Korean' },
  { code: 'hi', label: 'Hindi' },
  { code: 'ar', label: 'Arabic' },
  { code: 'de', label: 'German' },
] as const;
export type TranslateTo = (typeof TRANSLATE_TO_OPTIONS)[number]['code'];
export const DEFAULT_TRANSLATE_TO: TranslateTo = 'es';

export function TranslateOptions({ translateTo, onTranslateToChange, echoTargetLanguage, onEchoTargetLanguageChange, disabled = false }: {
  translateTo: TranslateTo;
  onTranslateToChange: (code: TranslateTo) => void;
  echoTargetLanguage: boolean;
  onEchoTargetLanguageChange: (echo: boolean) => void;
  disabled?: boolean;
}) {
  return <div className="mt-6 w-full space-y-4 text-left">
    <div>
      <label htmlFor="translate-to" className="text-sm font-medium text-white">Translate to</label>
      <select id="translate-to" value={translateTo} disabled={disabled}
        onChange={event => onTranslateToChange(event.target.value as TranslateTo)}
        className="mt-2 w-full rounded-lg border border-[#444] bg-[#101010] px-3 py-2 text-sm text-white disabled:opacity-60">
        {TRANSLATE_TO_OPTIONS.map(option =>
          <option key={option.code} value={option.code}>{option.label} ({option.code})</option>)}
      </select>
      <p className="mt-2 text-xs text-muted-foreground">Speak in any language. The agent waits for you, then speaks the translation.</p>
    </div>
    <label htmlFor="echo-target-language" className="flex items-center justify-between gap-3 text-sm font-medium text-white">
      <span>Echo speech already in the target language</span>
      <input id="echo-target-language" type="checkbox" checked={echoTargetLanguage} disabled={disabled}
        onChange={event => onEchoTargetLanguageChange(event.target.checked)} className="h-4 w-4 accent-primary" />
    </label>
  </div>;
}
