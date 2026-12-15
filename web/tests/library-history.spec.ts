import type { Page } from '@playwright/test'
import { expect, libraryPage, test } from './fixtures'

const prefix = 'sillage:library-scroll:'

async function grid(page: Page) {
  await page.setViewportSize({ width: 375, height: 800 })
  await page.route('**/api/v1/library*', route => route.fulfill({ json: libraryPage(
    Array.from({ length: 24 }, (_, i) => ({
      id: i + 1, tags: [], has_note: false, has_media: false, has_transcript: false,
      sources: [{ id: i + 1, title: 'Carte ' + (i + 1), publisher: null, provider: 'youtube' }],
    })),
  ) }))
}

test('borne les positions récentes et efface seulement leur espace à la déconnexion', async ({ page }) => {
  await grid(page)
  await page.goto('/')
  await expect(page.getByRole('link', { name: 'Consulter : Carte 1', exact: true })).toBeVisible()
  await page.evaluate(prefix => {
    sessionStorage.setItem('sillage:oidc:recette', 'à conserver')
    for (let i = 0; i < 70; i++) sessionStorage.setItem(prefix + 'ancien-' + i, JSON.stringify({ y: 120, savedAt: i }))
  }, prefix)
  await page.getByRole('link', { name: 'Consulter : Carte 2', exact: true }).click()
  const keys = await page.evaluate(prefix => Object.keys(sessionStorage).filter(key => key.startsWith(prefix)), prefix)
  expect(keys).toHaveLength(64)
  expect(keys).toContain(prefix + 'ancien-69')
  expect(keys).not.toContain(prefix + 'ancien-0')
  await page.goBack()
  // La fixture de session est partagée par les workers. Isoler la réponse de déconnexion.
  let loggedOut = false
  await page.route('**/api/v1/auth/logout', route => {
    loggedOut = true
    return route.fulfill({ status: 204 })
  })
  await page.route('**/api/v1/auth/session', route => loggedOut
    ? route.fulfill({ json: { authenticated: false, csrf_token: 'fixture' } })
    : route.continue())
  await page.getByRole('button', { name: 'Ouvrir la navigation' }).click()
  await page.getByText('Session', { exact: true }).click()
  await page.getByRole('button', { name: 'Se déconnecter', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Se connecter', exact: true })).toBeVisible()
  expect(await page.evaluate(prefix => Object.keys(sessionStorage).filter(key => key.startsWith(prefix)), prefix)).toEqual([])
  expect(await page.evaluate(() => sessionStorage.getItem('sillage:oidc:recette'))).toBe('à conserver')
})

test('deux entrées de même URL gardent leur repère dans les deux sens et au rechargement', async ({ page }) => {
  await grid(page)
  const first = page.locator('#library-video-5')
  const second = page.locator('#library-video-9')
  const scroll = (element: Element) => window.scrollTo(0, scrollY + element.getBoundingClientRect().top + 18)
  const top = (element: Element) => Math.round(element.getBoundingClientRect().top)
  await page.goto('/')
  await first.evaluate(scroll)
  const firstTop = await first.evaluate(top)
  await first.getByRole('link', { name: /^Consulter/ }).click()
  await page.getByRole('link', { name: 'Sillage, accueil' }).click()
  await second.evaluate(scroll)
  const secondTop = await second.evaluate(top)
  const secondKey = await page.evaluate(() => history.state.key as string)
  await page.goBack()
  await expect(page).toHaveURL('/videos/5')
  await expect(second).toHaveCount(0)
  expect(await page.evaluate(key => Math.round(JSON.parse(sessionStorage.getItem(key)!).top), prefix + secondKey)).toBe(secondTop)
  await page.goBack()
  await expect.poll(() => first.evaluate(top)).toBe(firstTop)
  await page.goForward()
  await expect(page).toHaveURL('/videos/5')
  await expect(first).toHaveCount(0)
  await page.goForward()
  await expect.poll(() => second.evaluate(top)).toBe(secondTop)
  await page.reload()
  await expect.poll(() => second.evaluate(top)).toBe(secondTop)
})

test('une position corrompue et un stockage plein laissent la bibliothèque navigable', async ({ page }) => {
  await grid(page)
  await page.goto('/?sort=oldest')
  await page.getByRole('link', { name: 'Consulter : Carte 2', exact: true }).click()
  await page.evaluate(prefix => {
    for (const key of Object.keys(sessionStorage)) {
      if (key.startsWith(prefix)) sessionStorage.setItem(key, '{"y":"incorrect"}')
    }
    const original = Storage.prototype.setItem
    Storage.prototype.setItem = function (key, value) {
      if (key.startsWith(prefix)) throw new DOMException('Recette du quota', 'QuotaExceededError')
      return original.call(this, key, value)
    }
  }, prefix)
  await page.goBack()
  await expect(page).toHaveURL('/?sort=oldest')
  await expect(page.getByRole('link', { name: 'Consulter : Carte 1', exact: true })).toBeVisible()
  await expect.poll(() => page.evaluate(() => scrollY)).toBe(0)
  await page.getByRole('link', { name: 'Consulter : Carte 1', exact: true }).click()
  await expect(page).toHaveURL('/videos/1')
})

test('un départ refusé conserve le brouillon puis restaure le repli si la carte a disparu', async ({ page, request }) => {
  const title = 'trLibraryHistoryGuard' + test.info().retry
  const created = await request.post('/api/v1/videos', { data: { url: 'https://youtu.be/' + title } })
  expect(created.status()).toBe(201)
  const video = await created.json()
  let removed = false
  let release!: () => void
  const lateTags = new Promise<void>(resolve => { release = resolve })
  await page.setViewportSize({ width: 375, height: 800 })
  await page.route('**/api/v1/library*', route => {
    const cards = Array.from({ length: 24 }, (_, i) => ({
      ...video, id: i === 6 ? video.id : 900_000 + i,
    }))
    return route.fulfill({ json: libraryPage(removed ? cards.filter(item => item.id !== video.id) : cards) })
  })
  await page.route('**/api/v1/tags', async route => {
    if (removed) await lateTags
    return route.fulfill({ json: { tags: [{ id: 7, name: removed ? 'Libellé retrouvé' : 'Tag n° 7' }] } })
  })
  await page.route('**/api/v1/videos/' + video.id + '/note', route => route.request().method() === 'PUT'
    ? route.fulfill({ status: 413, json: { error: { code: 'payload_too_large' } } })
    : route.continue())
  await page.goto('/?tag_id=7')
  const anchor = page.locator('#library-video-' + video.id)
  await anchor.evaluate(element => scrollTo(0, scrollY + element.getBoundingClientRect().top + 18))
  const y = await page.evaluate(() => scrollY)
  await anchor.getByRole('link', { name: /^Consulter/ }).click()
  const editor = page.getByRole('textbox', { name: 'Note Markdown' })
  await editor.fill('Brouillon à garder')
  await page.goBack()
  const guard = page.getByRole('dialog', { name: 'Quitter la note ?' })
  await guard.getByRole('button', { name: 'Rester sur la note' }).click()
  await expect(editor).toHaveText('Brouillon à garder')
  await expect(page).toHaveURL('/videos/' + video.id)
  removed = true
  await page.goBack()
  await guard.getByRole('button', { name: 'Quitter malgré le risque' }).click()
  await expect(page).toHaveURL('/?tag_id=7')
  await expect(page.locator('.video-grid article')).toHaveCount(23)
  await expect(anchor).toHaveCount(0)
  await expect.poll(() => page.evaluate(() => scrollY)).toBe(y)
  release()
  await expect(page.getByRole('button', { name: 'Retirer le filtre de tag : Libellé retrouvé' })).toBeVisible()
  await expect.poll(() => page.evaluate(() => scrollY)).toBe(y)
})
