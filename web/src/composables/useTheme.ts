import { ref } from 'vue'

export type Theme = 'dark' | 'light'
export const accents = ['cyan', 'blue', 'violet', 'emerald', 'amber'] as const
export type Accent = (typeof accents)[number]
export const accentColors: Record<Accent, string> = {
  cyan: '#06b6d4',
  blue: '#3b82f6',
  violet: '#8b5cf6',
  emerald: '#10b981',
  amber: '#f59e0b',
}

const theme = ref<Theme>((localStorage.getItem('theme') as Theme) || 'dark')
const saved = localStorage.getItem('accent') as Accent
const accent = ref<Accent>(accents.includes(saved) ? saved : 'cyan')

function apply() {
  const el = document.documentElement
  el.classList.toggle('light', theme.value === 'light')
  if (accent.value === 'cyan') el.removeAttribute('data-accent')
  else el.setAttribute('data-accent', accent.value)
}
apply()

export function useTheme() {
  function setTheme(v: Theme) {
    theme.value = v
    localStorage.setItem('theme', v)
    apply()
  }
  function toggle() {
    setTheme(theme.value === 'dark' ? 'light' : 'dark')
  }
  function setAccent(v: Accent) {
    accent.value = v
    localStorage.setItem('accent', v)
    apply()
  }
  return { theme, accent, toggle, setTheme, setAccent }
}
