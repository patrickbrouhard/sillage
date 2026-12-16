import { expect, libraryPage, test } from './fixtures'

test('mesure le travail de recherche locale sur 5 000 tags', async ({ page }) => {
  const size = 5_000
  const prefix = 'Tag mesure '
  const tags = Array.from({ length: size }, (_, i) => ({ id: i + 1, name: prefix + (size - i) }))
  await page.addInitScript(prefix => {
    const counters = { normalized: 0, compared: 0 }
    const originalNormalize = String.prototype.normalize
    const originalCompare = String.prototype.localeCompare
    String.prototype.normalize = function (...args) {
      if (this.startsWith(prefix)) counters.normalized++
      return originalNormalize.apply(this, args)
    }
    String.prototype.localeCompare = function (...args) {
      if (this.startsWith(prefix)) counters.compared++
      return Reflect.apply(originalCompare, this, args)
    }
    Object.assign(window, { suggestionCounters: counters })
  }, prefix)
  await page.route('**/api/v1/tags', route => route.fulfill({ json: { tags } }))
  await page.route('**/api/v1/library*', route => route.fulfill({ json: libraryPage([]) }))
  const snapshot = () => page.evaluate(() => ({
    ...((window as Window & { suggestionCounters?: { normalized: number; compared: number } }).suggestionCounters!),
  }))
  const response = page.waitForResponse('**/api/v1/tags')
  await page.goto('/')
  await response
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
  const closed = await snapshot()
  const trigger = page.getByRole('button', { name: /^Filtres/ })
  await trigger.click()
  await expect(page.getByRole('listbox', { name: 'Filtrer par tag' }).getByRole('option')).toHaveCount(size)
  const open = await snapshot()
  const tag = page.getByRole('combobox', { name: 'Filtrer par tag' })
  await tag.fill(prefix + size)
  await expect(page.getByRole('listbox', { name: 'Filtrer par tag' }).getByRole('option')).toHaveCount(1)
  const typed = await snapshot()
  console.log(JSON.stringify({ closed, open, typed }))
  if (!process.env.SILLAGE_SUGGESTION_BASELINE) {
    expect(closed).toEqual({ normalized: 0, compared: 0 })
    expect(open.normalized).toBe(size)
    expect(typed).toEqual({ normalized: open.normalized + 1, compared: open.compared })
  }
})
