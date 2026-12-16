import { expect, libraryPage, test } from './fixtures'

const publisher = {
  id: 8, provider: 'youtube', external_id: 'UCfirst',
  name: 'Les ateliers du code et des systèmes distribués',
}
const longPublisher = { ...publisher, name: publisher.name + ' ' + 'Hyperdocumentation'.repeat(4) }
const other = {
  id: 9, provider: 'youtube', external_id: 'UCsecond',
  name: 'Observatoire des systèmes et des publications techniques',
}
const tags = [{ id: 7, name: 'SQLite' }, { id: 12, name: 'Architecture et conception logicielle' }]
const cards = Array.from({ length: 4 }, (_, count) => ({
  id: 100 + count,
  sources: [
    { id: 100 + count, provider: 'youtube', publisher: count === 3 ? longPublisher : publisher, title: 'Transactions SQLite — Partie ' + (count + 1), duration_ms: 125000 },
    { id: 200 + count, provider: 'youtube', publisher: other, title: 'Un autre point de vue' },
  ],
  tags,
  has_media: count > 0, has_transcript: count > 1, has_note: count > 2,
}))

for (const theme of ['light', 'dark'] as const) {
  for (const width of [1440, 2560, 320, 375]) {
    test('cartes, indicateurs et focus à ' + width + ' px en ' + theme, async ({ page }) => {
      await page.setViewportSize({ width, height: 900 })
      await page.emulateMedia({ colorScheme: theme })
      const firstPage = width === 2560
        ? Array.from({ length: 24 }, (_, i) => ({ ...cards[i % cards.length], id: 100 + i }))
        : cards
      await page.route('**/api/v1/library*', route => {
        const secondPage = new URL(route.request().url()).searchParams.get('page') === '2'
        const items = secondPage ? [{ ...cards[0], id: 124 }] : firstPage
        return route.fulfill({ json: libraryPage(items, secondPage ? 2 : 1, width === 2560 ? 25 : cards.length) })
      })
      await page.route('**/api/v1/tags', route => route.fulfill({ json: { tags } }))
      await page.route('**/api/v1/publishers', route => route.fulfill({ json: { publishers: [publisher, other] } }))
      await page.goto('/?publisher_id=009')
      const grid = page.locator('.video-grid')
      await expect(grid.locator('article')).toHaveCount(firstPage.length)
      for (let count = 0; count <= 3; count++) {
        const card = grid.locator('article').nth(count)
        const indicators = card.getByRole('list', { name: 'Contenus de la vidéo' })
        await expect(indicators.locator('li')).toHaveCount(count)
        const alternate = card.getByRole('link', { name: other.name })
        await expect(alternate).toHaveAttribute('href', '/?publisher_id=9')
        await expect(card).toContainText('Autre source')
        const content = (await card.locator('.card-metadata').boundingBox())!
        const label = (await card.locator('.publisher').first().boundingBox())!
        const title = (await card.getByRole('heading').boundingBox())!
        const alternateLine = (await card.locator('.publisher').last().boundingBox())!
        const tagLine = (await card.getByRole('list', { name: 'Tags' }).boundingBox())!
        expect(label.x).toBe(content.x)
        expect(label.y).toBeGreaterThanOrEqual(title.y + title.height)
        expect(tagLine.y).toBeGreaterThanOrEqual(alternateLine.y + alternateLine.height)
        expect(alternateLine.y).toBeGreaterThanOrEqual(content.y + content.height)
        if (count) {
          const icons = (await indicators.boundingBox())!
          expect(icons.x + icons.width).toBeCloseTo(content.x + content.width, 0)
          if (width === 320 && count === 3) {
            expect(icons.y - label.y - label.height).toBeCloseTo(4, 0)
          } else {
            expect(icons.y).toBeCloseTo(label.y, 0)
            expect(icons.x).toBeGreaterThan(label.x + label.width)
          }
        } else {
          expect(content.height).toBe(label.height)
        }
        await card.getByRole('link', { name: count === 3 ? longPublisher.name : publisher.name }).click({ trial: true })
      }
      await expect(grid.locator('article').nth(3).getByRole('list', { name: 'Contenus de la vidéo' }).locator('li'))
        .toHaveText(['Média local enregistré', 'Transcription acquise', 'Note non vide'])
      const article = grid.locator('article').first()
      const primary = article.getByRole('link', { name: publisher.name })
      await article.getByRole('link', { name: /^Consulter/ }).focus()
      await page.keyboard.press('Tab')
      await expect(primary).toBeFocused()
      await page.evaluate(() => window.scrollTo(0, 0))
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
      await page.screenshot({ path: 'test-results/library-review/cartes-' + width + '-' + theme + '.png', fullPage: true })

      if (width === 2560) {
        const layout = await grid.evaluate(element => {
          const style = getComputedStyle(element)
          return {
            width: element.clientWidth,
            viewport: document.body.clientWidth,
            columns: style.gridTemplateColumns.split(' ').map(value => parseFloat(value)),
            gap: style.gap,
          }
        })
        expect(layout.width).toBe(layout.viewport - 64)
        expect(layout.columns).toHaveLength(8)
        expect(Math.min(...layout.columns)).toBeGreaterThanOrEqual(270)
        expect(layout.gap).toBe('16px')
        await page.getByRole('link', { name: 'Suivante' }).click()
        await expect(page.getByText('Page 2 sur 2')).toBeVisible()
        await expect(grid.locator('article')).toHaveCount(1)
        await expect(page).toHaveURL('/?publisher_id=009&page=2')
        await page.getByRole('link', { name: 'Précédente' }).click()
        await expect(grid.locator('article')).toHaveCount(24)

        await page.goto('/search?q=SQLite')
        await expect(page.locator('main')).toHaveCSS('max-width', '1400px')
      }

      if (width === 320) {
        const trigger = page.getByRole('button', { name: /^Filtres/ })
        await trigger.click()
        const input = page.getByRole('combobox', { name: 'Filtrer par tag' })
        await expect(input).toBeFocused()
        await input.fill('SQLite')
        await input.press('ArrowDown')
        await input.press('Enter')
        const remove = page.getByRole('button', { name: 'Retirer le filtre de tag : SQLite' })
        const panel = page.getByRole('region', { name: 'Filtrage de la bibliothèque' })
        await expect(remove).toBeVisible()
        await expect(panel).toBeVisible()
        const criteriaBox = await remove.boundingBox()
        expect((await panel.boundingBox())!.y).toBeGreaterThanOrEqual(criteriaBox!.y + criteriaBox!.height)
        await page.screenshot({ path: 'test-results/library-review/panneau-320-' + theme + '.png' })
        await input.press('Escape')
        await expect(panel).not.toBeVisible()
        await remove.click()
        await expect(remove).toHaveCount(0)
      }
    })
  }
}

test('le panneau suit son bouton visible et se ferme quand il quitte le viewport', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 570 })
  await page.route('**/api/v1/library*', route => route.fulfill({ json: libraryPage(cards) }))
  await page.route('**/api/v1/tags', route => route.fulfill({ json: {
    tags: Array.from({ length: 70 }, (_, i) => ({ id: i + 1, name: 'Tag ' + i })),
  } }))
  await page.goto('/')
  const trigger = page.getByRole('button', { name: /^Filtres/ })
  await trigger.click()
  const input = page.getByRole('combobox', { name: 'Filtrer par tag' })
  const panel = page.getByRole('region', { name: 'Filtrage de la bibliothèque' })
  const list = panel.getByRole('listbox', { name: 'Filtrer par tag' })
  await expect(list.getByRole('option')).toHaveCount(70)
  const before = (await panel.boundingBox())!.y
  await page.evaluate(() => scrollTo(0, 12))
  await expect.poll(async () => Math.round((await panel.boundingBox())!.y)).toBe(Math.round(before - 12))
  const anchored = (await panel.boundingBox())!.y
  await list.evaluate(element => { element.scrollTop = 90 })
  await expect.poll(async () => (await panel.boundingBox())!.y).toBe(anchored)
  await page.setViewportSize({ width: 375, height: 630 })
  await expect.poll(async () => (await panel.boundingBox())!.width).toBe(340)
  await input.press('Escape')
  await expect(list).toHaveCount(0)
  await expect(panel).toBeVisible()
  await input.press('Escape')
  await expect(trigger).toBeFocused()
  await trigger.click()
  await expect(input).toBeFocused()
  await page.evaluate(() => scrollTo(0, 400))
  await expect(panel).not.toBeVisible()
  await expect(page.locator('main')).toBeFocused()
  await page.evaluate(() => scrollTo(0, 0))
  await trigger.click()
  await page.getByRole('searchbox').click()
  await expect(panel).not.toBeVisible()
  await expect(page.getByRole('searchbox')).toBeFocused()
})
