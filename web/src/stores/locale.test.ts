import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n, matchLocale } from '../i18n'
import { useLocaleStore } from './locale'

describe('matchLocale', () => {
  it.each([
    [['de-AT', 'en'], 'de'],
    [['pt-PT'], 'pt-BR'],
    [['xx', 'he-IL'], 'he'],
    [['xx'], 'en'],
    [[], 'en'],
  ])('%j gives %s', (wanted, code) => {
    expect(matchLocale(wanted)).toBe(code)
  })
})

describe('locale store', () => {
  beforeEach(() => {
    localStorage.clear()
    setActivePinia(createPinia())
  })

  it('switches the text, language and direction, and remembers the choice', async () => {
    await useLocaleStore().choose('he')
    expect(i18n.global.t('language.label')).toBe('שפה')
    expect(document.documentElement.lang).toBe('he')
    expect(document.documentElement.dir).toBe('rtl')

    setActivePinia(createPinia())
    expect(useLocaleStore().locale).toBe('he')
  })

  it('ignores a saved language that Sophidora does not have', () => {
    localStorage.setItem('sophidora.locale', 'xx')
    expect(useLocaleStore().locale).toBe(matchLocale(navigator.languages))
  })
})

