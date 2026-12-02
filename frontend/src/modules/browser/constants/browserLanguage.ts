export interface BrowserLanguageOption {
  value: string
  label: string
}

export const BROWSER_LANGUAGE_LOCALE_OPTIONS: BrowserLanguageOption[] = [
  { value: 'en-US', label: 'English US (en-US)' },
  { value: 'en-GB', label: 'English UK (en-GB)' },
  { value: 'zh-CN', label: '简体中文 (zh-CN)' },
  { value: 'zh-HK', label: '繁體中文香港 (zh-HK)' },
  { value: 'zh-TW', label: '繁體中文台灣 (zh-TW)' },
  { value: 'ja-JP', label: '日本語 (ja-JP)' },
  { value: 'ko-KR', label: '한국어 (ko-KR)' },
  { value: 'fr-FR', label: 'Français (fr-FR)' },
  { value: 'de-DE', label: 'Deutsch (de-DE)' },
  { value: 'es-ES', label: 'Español (es-ES)' },
  { value: 'pt-BR', label: 'Português Brasil (pt-BR)' },
  { value: 'ru-RU', label: 'Русский (ru-RU)' },
  { value: 'nl-NL', label: 'Nederlands (nl-NL)' },
]

export const DEFAULT_BROWSER_LANGUAGE_OPTIONS: BrowserLanguageOption[] = [
  { value: '', label: '跟随系统语言' },
  { value: 'fingerprint', label: '跟随指纹 / 代理语言' },
  ...BROWSER_LANGUAGE_LOCALE_OPTIONS,
]

export function getProfileBrowserLanguageOptions(defaultLanguage?: string): BrowserLanguageOption[] {
  const defaultDesc = formatDefaultBrowserLanguageLabel(defaultLanguage)
  return [
    { value: '', label: `跟随全局默认 (${defaultDesc})` },
    { value: 'system', label: '跟随系统语言' },
    { value: 'fingerprint', label: '跟随指纹 / 代理语言' },
    ...BROWSER_LANGUAGE_LOCALE_OPTIONS,
  ]
}

export function formatDefaultBrowserLanguageLabel(value?: string): string {
  const trimmed = (value || '').trim()
  if (!trimmed) return '跟随系统语言'
  if (trimmed === 'fingerprint') return '跟随指纹 / 代理语言'
  const matched = BROWSER_LANGUAGE_LOCALE_OPTIONS.find(item => item.value.toLowerCase() === trimmed.toLowerCase())
  return matched ? matched.label : trimmed
}

export function formatProfileBrowserLanguageLabel(value?: string, defaultLanguage?: string): string {
  const trimmed = (value || '').trim()
  if (!trimmed) return `跟随全局默认 (${formatDefaultBrowserLanguageLabel(defaultLanguage)})`
  if (trimmed === 'system') return '跟随系统语言'
  if (trimmed === 'fingerprint') return '跟随指纹 / 代理语言'
  const matched = BROWSER_LANGUAGE_LOCALE_OPTIONS.find(item => item.value.toLowerCase() === trimmed.toLowerCase())
  return matched ? matched.label : trimmed
}
