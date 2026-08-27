import { reactive, computed } from 'vue'

type Locale = 'en' | 'ru'

const state = reactive({
  locale: (localStorage.getItem('locale') || 'en') as Locale,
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
  localStorage.setItem('locale', locale)
  loadLocale(locale)
}

function t(key: string): string {
  return state.messages[key] || key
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