import { reactive, computed } from 'vue'

type Locale = 'en'

const state = reactive({
  locale: 'en' as Locale,
  messages: {} as Record<string, string>,
})

async function loadLocale(locale: Locale) {
  try {
    const mod = await import(`../locales/${locale}.json`)
    state.messages = mod.default || mod
  } catch {
    state.messages = {}
  }
}

function setLocale(locale: Locale) {
  state.locale = locale
  loadLocale(locale)
}

function t(key: string, params?: Record<string, string | number>): string {
  let s = state.messages[key] || key
  if (params) for (const k of Object.keys(params)) s = s.split(`{${k}}`).join(String(params[k]))
  return s
}

loadLocale(state.locale)

export function useI18n() {
  return {
    locale: computed(() => state.locale),
    messages: computed(() => state.messages),
    t,
    setLocale,
  }
}