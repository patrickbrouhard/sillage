import { expect, libraryPage, test } from './fixtures'

const channel = { id: 8, provider: 'youtube', external_id: 'UC8', name: 'Les ateliers du code' }

function card(id: number) {
  return {
    id, created_at: '2026-10-10T12:00:00Z',
    sources: [{
      id, provider: 'youtube', title: 'Vidéo de recette ' + id, publisher: channel,
      duration_ms: 120000, thumbnail_url: null,
    }],
    tags: [{ id: 7, name: 'SQLite' }],
    has_media: true, has_transcript: true, has_note: true,
  }
}

test('combine les critères et conserve le tri en changeant de page', async ({ page }) => {
  await page.route('**/api/v1/tags', route => route.fulfill({ json: {
    tags: [{ id: 7, name: 'SQLite' }, { id: 12, name: 'Linux' }],
  } }))
  await page.route('**/api/v1/publishers', route => route.fulfill({ json: {
    publishers: [channel, { ...channel, id: 9, external_id: 'UChomonyme' }],
  } }))
  await page.route('**/api/v1/library*', route => {
    const number = Number(new URL(route.request().url()).searchParams.get('page') ?? 1)
    return route.fulfill({ json: libraryPage([card(number)], number, 55) })
  })
  await page.goto('/?other=kept&page=2&' + Array(32).fill('tag_id=7').join('&'))
  const trigger = page.getByRole('button', { name: /^Filtres/ })
  await trigger.click()
  const tag = page.getByRole('combobox', { name: 'Filtrer par tag' })
  await tag.fill('SQLite')
  await expect(page.getByRole('listbox')).toHaveCount(0)
  await tag.fill('Linux')
  await tag.press('ArrowDown')
  await tag.press('Enter')
  await expect(tag).toHaveValue('')
  await expect(page).toHaveURL('/?other=kept&tag_id=7&tag_id=12')
  await expect(trigger).toHaveAttribute('aria-expanded', 'true')

  const publisher = page.getByRole('combobox', { name: 'Filtrer par compte de publication' })
  await publisher.fill('UChomonyme')
  await publisher.press('ArrowDown')
  await publisher.press('Enter')
  await page.getByRole('combobox', { name: 'Média local', exact: true }).selectOption('true')
  await page.getByRole('combobox', { name: 'Transcription', exact: true }).selectOption('true')
  await page.getByRole('combobox', { name: 'Note', exact: true }).selectOption('false')
  await expect(trigger.locator('.filter-count')).toHaveText('6')
  await trigger.click()
  await page.getByRole('combobox', { name: 'Trier par' }).selectOption('duration_desc')
  await expect(page.getByRole('status')).toHaveText('55 vidéos')
  await page.getByRole('link', { name: 'Suivante' }).click()
  const base = '/?other=kept&tag_id=7&tag_id=12&publisher_id=9&has_media=true&has_transcript=true&has_note=false&sort=duration_desc'
  await expect(page).toHaveURL(base + '&page=2')
  await expect(page.getByRole('navigation', { name: 'Pagination de la bibliothèque' })).toContainText('Page 2 sur 3')
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Vidéo de recette 2' })).toBeVisible()
  await expect(page.getByRole('list', { name: 'Contenus de la vidéo' })).toHaveText('Média local enregistréTranscription acquiseNote non vide')
  await page.getByRole('button', { name: 'Retirer le filtre de tag : Linux' }).click()
  await expect(page).toHaveURL(base.replace('&tag_id=12', ''))
  await expect(trigger).toBeFocused()
})

test('restaure une carte après un retour et un rechargement asynchrones', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 800 })
  let changed = false
  const pending: { release?: () => void } = {}
  function releaseRequest() {
    pending.release?.()
    delete pending.release
  }
  await page.route('**/api/v1/library*', async route => {
    if (changed) await new Promise<void>(resolve => { pending.release = resolve })
    const ids = Array.from({ length: 24 }, (_, i) => 100 + i)
    return route.fulfill({ json: libraryPage((changed ? ids.slice(1) : ids).map(card), 2, 60) })
  })
  await page.goto('/?tag_id=7&sort=oldest&page=2')
  const anchor = page.locator('#library-video-109')
  await anchor.evaluate(element => window.scrollTo(0, window.scrollY + element.getBoundingClientRect().top + 18))
  const top = await anchor.evaluate(element => element.getBoundingClientRect().top)
  await anchor.getByRole('link', { name: /^Consulter/ }).click()
  await expect(page).toHaveURL('/videos/109')
  changed = true
  await page.goBack()
  await expect(page.getByRole('status')).toHaveText('Chargement de la bibliothèque…')
  await expect.poll(() => Boolean(pending.release)).toBe(true)
  releaseRequest()
  await expect(page).toHaveURL('/?tag_id=7&sort=oldest&page=2')
  await expect.poll(() => anchor.evaluate(element => Math.round(element.getBoundingClientRect().top))).toBe(Math.round(top))
  await page.reload()
  await expect.poll(() => Boolean(pending.release)).toBe(true)
  releaseRequest()
  await expect.poll(() => anchor.evaluate(element => Math.round(element.getBoundingClientRect().top))).toBe(Math.round(top))
  changed = false
  await page.goto('/?tag_id=12&sort=oldest&page=2')
  await expect(anchor).toBeAttached()
  await expect.poll(() => page.evaluate(() => scrollY)).toBe(0)
})

test('ouvre le publisher de la carte comme lien natif à critère unique', async ({ page, context }) => {
  await page.route('**/api/v1/library*', route => route.fulfill({ json: libraryPage([card(42)]) }))
  await page.goto('/?tag_id=7&sort=title_asc')
  const article = page.locator('.video-card')
  const publisher = article.getByRole('link', { name: channel.name })
  await expect(article.locator('a a')).toHaveCount(0)
  await expect(publisher).toHaveAttribute('href', '/?publisher_id=8')
  await article.getByRole('link', { name: /^Consulter/ }).focus()
  await page.keyboard.press('Tab')
  await expect(publisher).toBeFocused()
  const [tab] = await Promise.all([
    context.waitForEvent('page'),
    publisher.click({ modifiers: ['ControlOrMeta'] }),
  ])
  await tab.waitForURL('**/?publisher_id=8')
  await tab.close()
  await expect(page).toHaveURL('/?tag_id=7&sort=title_asc')
  await publisher.press('Enter')
  await expect(page).toHaveURL('/?publisher_id=8')
})

test('les graphies décimales partagent leurs libellés, suggestions et suppressions', async ({ page }) => {
  await page.route('**/api/v1/tags', route => route.fulfill({ json: {
    tags: [{ id: 7, name: 'SQLite' }, { id: 12, name: 'Linux' }],
  } }))
  await page.route('**/api/v1/publishers', route => route.fulfill({ json: { publishers: [channel] } }))
  await page.route('**/api/v1/library*', route => route.fulfill({ json: libraryPage([card(42)]) }))
  const url = '/?tag_id=07&tag_id=7&publisher_id=008&other=kept'
  const requested = page.waitForRequest(request => request.url().includes('/api/v1/library?'))
  await page.goto(url)
  expect(new URL((await requested).url()).search).toBe('?tag_id=07&tag_id=7&publisher_id=008')
  await expect(page.getByRole('button', { name: 'Retirer le filtre de tag : SQLite' })).toHaveCount(1)
  await expect(page.getByRole('button', { name: 'Retirer le filtre : Les ateliers du code' })).toBeVisible()
  await expect(page.getByText('Autre source')).toHaveCount(0)
  await page.getByRole('button', { name: /^Filtres/ }).click()
  const tag = page.getByRole('combobox', { name: 'Filtrer par tag' })
  await tag.fill('SQLite')
  await expect(page.getByRole('option', { name: 'SQLite', exact: true })).toHaveCount(0)
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'Retirer le filtre de tag : SQLite' }).click()
  await expect(page).toHaveURL('/?publisher_id=008&other=kept')
  await page.goBack()
  await expect(page).toHaveURL(url)
})

test('les int64 de l’URL restent exacts et les requêtes invalides restent visibles', async ({ page }) => {
  await page.route('**/api/v1/tags', route => route.fulfill({ json: {
    tags: [{ id: 9007199254740992, name: 'Libellé arrondi ambigu' }],
  } }))
  await page.goto('/?tag_id=09007199254740993&tag_id=9007199254740993&other=kept')
  await expect(page.getByRole('button', { name: 'Retirer le filtre de tag : Tag n° 9007199254740993' })).toHaveCount(1)
  await expect(page.getByText('Libellé arrondi ambigu')).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'Aucune vidéo pour ce tag' })).toBeVisible()
  await page.getByRole('button', { name: /Retirer le filtre de tag/ }).click()
  await expect(page).toHaveURL('/?other=kept')
  for (const invalid of ['-7', '9223372036854775808', '0']) {
    await page.goto('/?tag_id=' + invalid)
    await expect(page.getByRole('alert')).toContainText('Un paramètre de bibliothèque est invalide.')
  }
  await page.goto('/?' + Array(33).fill('tag_id=07').join('&'))
  await expect(page.getByRole('alert')).toContainText('Un paramètre de bibliothèque est invalide.')
  await expect(page.getByRole('button', { name: 'Retirer le filtre de tag : Tag n° 7' })).toHaveCount(1)
})
