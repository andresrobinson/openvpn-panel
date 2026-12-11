import { ref } from 'vue'

export type Theme = 'dark' | 'light'
const theme = ref<Theme>((localStorage.getItem('theme') as Theme) || 'dark')

function apply() {
  document.documentElement.classList.toggle('light', theme.value === 'light')
}
apply()

export function useTheme() {
  function toggle() {
    theme.value = theme.value === 'dark' ? 'light' : 'dark'
    localStorage.setItem('theme', theme.value)
    apply()
  }
  return { theme, toggle }
}
