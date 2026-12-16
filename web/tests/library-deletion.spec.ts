import type { Page } from '@playwright/test'
import { expect, libraryPage, test } from './fixtures'

/** Prépare une entrée identique à celle produite par une suppression confirmée. */
async function deletionEntry(page: Page, pending: boolean, query = '?has_note=true') {
  await page.addInitScript(({ pending, query }) => {
    if (location.pathname === '/' && location.search === query && !history.state?.usr) {
      history.replaceState({
        ...history.state, usr: {
          libraryDeletionEntry: 'retour-42',
          videoDeletion: { id: 42, pending },
        },
      }, '')
    }
  }, { pending, query })
}

function emptyPage(number = 1, total = 0) {
  return libraryPage([], number, total)
}

for (const status of [202, 204, 500]) {
  test('un réessai différé reste sur son entrée pour HTTP ' + status, async ({ page }) => {
    let release!: () => void
    let requests = 0
    const gate = new Promise<void>(resolve => { release = resolve })
    await deletionEntry(page, true)
    await page.route('**/api/v1/library*', route => route.fulfill({ json: emptyPage() }))
    await page.route('**/api/v1/videos/42', async route => {
      requests++
      await gate
      await route.fulfill({ status, ...(status === 202 ? { json: { status: 'purge_pending' } } : {}) })
    })
    await page.goto('/?has_note=true')
    const retry = page.getByRole('button', { name: 'Réessayer le nettoyage' })
    await retry.click()
    await expect(page.getByRole('button', { name: 'Nettoyage en cours…' })).toBeDisabled()
    release()
    if (status === 204) {
      await expect(page.getByText('Vidéo supprimée définitivement.')).toBeVisible()
      await expect(retry).toHaveCount(0)
    } else {
      await expect(retry).toBeEnabled()
      await expect(page.getByText('Nettoyage non confirmé.', { exact: false })).toHaveCount(status === 500 ? 1 : 0)
    }
    await expect(page).toHaveURL('/?has_note=true')
    expect(requests).toBe(1)
  })
}

for (const destination of ['filtre', 'page', 'fiche', 'route'] as const) {
  test('un résultat de nettoyage obsolète laisse la destination intacte : ' + destination, async ({ page }) => {
    let release!: () => void
    let started!: () => void
    const received = new Promise<void>(resolve => { started = resolve })
    const gate = new Promise<void>(resolve => { release = resolve })
    await deletionEntry(page, true)
    await page.route('**/api/v1/library*', route => {
      const current = new URL(route.request().url()).searchParams
      const mock = {
        id: 43, tags: [], has_media: false, has_note: true, has_transcript: false,
        sources: [{ id: 43, title: 'Une autre vidéo', publisher: null, provider: 'youtube' }],
      }
      return route.fulfill({ json: libraryPage([mock], Number(current.get('page') ?? 1), 30) })
    })
    await page.route('**/api/v1/videos/42', async route => {
      started()
      await gate
      await route.fulfill({ ...(destination === 'page'
        ? { status: 500, json: { error: { code: 'internal_error' } } }
        : { status: 204 }) })
    })
    await page.goto('/?has_note=true')
    await page.getByRole('button', { name: 'Réessayer le nettoyage' }).click()
    await received
    if (destination === 'filtre') await page.getByRole('button', { name: 'Retirer le filtre : Avec note' }).click()
    if (destination === 'page') await page.getByRole('link', { name: 'Suivante' }).click()
    if (destination === 'fiche') await page.getByRole('link', { name: 'Consulter : Une autre vidéo' }).click()
    if (destination === 'route') await page.getByRole('link', { name: 'Ajouter une vidéo' }).click()
    const expected = { filtre: '/', page: '/?has_note=true&page=2', fiche: '/videos/43', route: '/videos/new' }
    await expect(page).toHaveURL(expected[destination])
    const completed = page.waitForEvent('requestfinished', request =>
      request.method() === 'DELETE' && request.url().endsWith('/api/v1/videos/42'))
    release()
    await completed
    await expect(page).toHaveURL(expected[destination])
    await expect(page.getByRole('complementary', { name: 'Résultat de suppression' })).toHaveCount(0)
    await page.goBack()
    await expect(page).toHaveURL('/?has_note=true')
    await expect(page.getByRole('button', { name: 'Réessayer le nettoyage' })).toBeEnabled()
    await page.goForward()
    await expect(page).toHaveURL(expected[destination])
  })
}

test('la confirmation expire pendant le chargement et le repositionnement reste possible', async ({ page }) => {
  await page.clock.install()
  await deletionEntry(page, false, '?page=2')
  let release!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  await page.route('**/api/v1/library*', async route => {
    const number = Number(new URL(route.request().url()).searchParams.get('page') ?? 1)
    if (number === 2) await gate
    await route.fulfill({ json: emptyPage(number) })
  })
  await page.goto('/?page=2')
  await expect(page.getByText('Vidéo supprimée définitivement.')).toBeVisible()
  await expect(page.getByText('Chargement de la bibliothèque…')).toBeVisible()
  await page.clock.fastForward(5_001)
  await expect(page.getByText('Vidéo supprimée définitivement.')).toHaveCount(0)
  release()
  await expect(page).toHaveURL('/')
  await expect(page.getByRole('heading', { name: 'Votre bibliothèque est encore vide' })).toBeVisible()
  await page.reload()
  await expect(page.getByText('Vidéo supprimée définitivement.')).toHaveCount(0)
})

test('une erreur de grille conserve le message, la relance et le contexte', async ({ page }) => {
  await page.clock.install()
  await deletionEntry(page, false, '?page=2&autre=conserv%C3%A9')
  let reads = 0
  await page.route('**/api/v1/library*', route => {
    const number = Number(new URL(route.request().url()).searchParams.get('page') ?? 1)
    if (++reads === 1) return route.fulfill({ status: 500 })
    return route.fulfill({ json: emptyPage(number) })
  })
  // L'URL native encode la valeur étrangère avant la lecture.
  await page.goto('/?page=2&autre=conservé')
  await expect(page.getByRole('alert')).toContainText('La bibliothèque n’a pas pu être chargée')
  await expect(page.getByText('Vidéo supprimée définitivement.')).toBeVisible()
  await page.clock.fastForward(5_001)
  await page.getByRole('button', { name: 'Réessayer', exact: true }).click()
  await expect(page).toHaveURL('/?autre=conserv%C3%A9')
  await expect(page.getByRole('heading', { name: 'Votre bibliothèque est encore vide' })).toBeVisible()
  await expect(page.getByText('Vidéo supprimée définitivement.')).toHaveCount(0)
})

test('deux entrées de purge conservent chacune leur notification', async ({ page }) => {
  await deletionEntry(page, true)
  let release!: () => void
  let started!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  const received = new Promise<void>(resolve => { started = resolve })
  await page.route('**/api/v1/library*', route => route.fulfill({ json: emptyPage(
    Number(new URL(route.request().url()).searchParams.get('page') ?? 1), 30,
  ) }))
  await page.route('**/api/v1/videos/42', async route => {
    started()
    await gate
    await route.fulfill({ status: 204 })
  })
  await page.route('**/api/v1/videos/43', route => route.fulfill({ status: 202, json: { status: 'purge_pending' } }))
  await page.goto('/?has_note=true')
  const retry = page.getByRole('button', { name: 'Réessayer le nettoyage' })
  await retry.click()
  await received
  await page.getByRole('link', { name: 'Suivante' }).click()
  await page.evaluate(() => {
    history.replaceState({
      ...history.state, usr: {
        libraryDeletionEntry: 'retour-43',
        videoDeletion: { id: 43, pending: true },
      },
    }, '')
  })
  await page.reload()
  release()
  await expect(retry).toBeEnabled()
  const second = page.waitForRequest(request => request.method() === 'DELETE' && request.url().endsWith('/api/v1/videos/43'))
  await retry.click()
  await second
  await expect(retry).toBeEnabled()
  await expect(page).toHaveURL('/?has_note=true&page=2')
  await page.goBack()
  await expect(page).toHaveURL('/?has_note=true')
  await expect(retry).toBeEnabled()
  await page.goForward()
  await expect(page).toHaveURL('/?has_note=true&page=2')
  await expect(retry).toBeEnabled()
})

test('C4 · un aller-retour groupé invalide le résultat ancien et accepte un nouveau réessai', async ({ page }) => {
  await deletionEntry(page, true)
  await page.route('**/api/v1/library*', route => route.fulfill({ json: emptyPage() }))
  let release!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  let requests = 0
  await page.route('**/api/v1/videos/42', async route => {
    if (++requests === 1) await gate
    await route.fulfill({ status: 204 })
  })
  await page.goto('/?has_note=true')
  const retry = page.getByRole('button', { name: 'Réessayer le nettoyage' })
  await retry.click()
  await expect.poll(() => requests).toBe(1)
  // Livrer les deux événements avant que React puisse rendre l'entrée intermédiaire.
  await page.evaluate(() => {
    const original = history.state
    const url = location.href
    for (const state of [{ ...original, key: 'other', usr: null }, original]) {
      history.replaceState(state, '', state === original ? url : '/?sort=oldest')
      dispatchEvent(new PopStateEvent('popstate', { state }))
    }
  })
  await expect(retry).toBeEnabled()
  const finished = page.waitForEvent('requestfinished', req => req.method() === 'DELETE')
  release()
  await finished
  await retry.click()
  await expect(page.getByText('Vidéo supprimée définitivement.')).toBeVisible()
  expect(requests).toBe(2)
})

test('C5 · en développement StrictMode conserve la confirmation directe', async ({ page }, info) => {
  // Le build de production ne rejoue pas les effets de montage de React.
  const { createServer } = await import('vite')
  const server = await createServer({
    configFile: false, cacheDir: info.outputPath('vite-cache'),
    server: { host: '127.0.0.1', port: 0, hmr: false },
  })
  try {
    await server.listen()
    await deletionEntry(page, false)
    await page.route('**/api/v1/**', route => {
      const path = new URL(route.request().url()).pathname
      if (path.endsWith('/session')) return route.fulfill({ json: { authenticated: true, csrf_token: 'fixture' } })
      if (path.endsWith('/library')) return route.fulfill({ json: emptyPage() })
      return route.fulfill({ json: { tags: [], publishers: [] } })
    })
    await page.goto(server.resolvedUrls!.local[0] + '?has_note=true')
    await expect(page.getByText('Aucune vidéo pour ces filtres')).toBeVisible()
    await expect(page.getByText('Vidéo supprimée définitivement.')).toBeVisible()
    await page.reload()
    await expect(page.getByText('Aucune vidéo pour ces filtres')).toBeVisible()
    await expect(page.getByText('Vidéo supprimée définitivement.')).toHaveCount(0)
  } finally {
    await server.close()
  }
})

test.describe('C2 · commandes avec une notification persistante', () => {
  test.use({ hasTouch: true })

  test('C3 · une erreur de grille reste réessayable sous le message de purge', async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 420 })
    await deletionEntry(page, true)
    let reads = 0
    await page.route('**/api/v1/library*', route => ++reads === 1
      ? route.fulfill({ status: 500 })
      : route.fulfill({ json: emptyPage() }))
    await page.route('**/api/v1/videos/42', route => route.fulfill({ status: 500 }))
    await page.goto('/?has_note=true')
    const reload = page.getByRole('button', { name: 'Réessayer', exact: true })
    await expect(reload).toBeVisible()
    const notice = page.getByRole('complementary', { name: 'Résultat de suppression' })
    await notice.getByRole('button').tap()
    await expect(notice.getByRole('alert')).toBeVisible()
    await page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight))
    const box = (await reload.boundingBox())!
    expect(box.y + box.height).toBeLessThan((await notice.boundingBox())!.y)
    await reload.tap()
    await expect(page.getByText('Aucune vidéo pour ces filtres')).toBeVisible()
    await expect(notice.getByRole('button')).toBeEnabled()
  })

  test('les filtres et la pagination restent utilisables au toucher à faible hauteur', async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 420 })
    await deletionEntry(page, true)
    const card = {
      id: 43, tags: [], has_media: false, has_note: true, has_transcript: false,
      sources: [{ id: 43, title: 'Une vidéo à consulter', publisher: null, provider: 'youtube' }],
    }
    await page.route('**/api/v1/library*', route => route.fulfill({ json: libraryPage(
      Array.from({ length: 4 }, (_, i) => ({ ...card, id: card.id + i })),
      Number(new URL(route.request().url()).searchParams.get('page') ?? 1), 30,
    ) }))
    await page.goto('/?has_note=true')
    const notice = page.getByRole('complementary', { name: 'Résultat de suppression' })
    const filters = page.getByRole('button', { name: /^Filtres/ })
    await filters.tap()
    await expect(page.getByRole('region', { name: 'Filtrage de la bibliothèque' })).toBeVisible()
    await filters.tap()
    await expect(page.getByRole('region', { name: 'Filtrage de la bibliothèque' })).toHaveCount(0)
    await expect(notice.getByRole('button', { name: 'Réessayer le nettoyage' })).toBeInViewport()
    const next = page.getByRole('link', { name: 'Suivante' })
    await next.waitFor()
    await page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight))
    await expect(next).toBeInViewport()
    const nextBox = (await next.boundingBox())!
    expect(nextBox.y + nextBox.height).toBeLessThan((await notice.boundingBox())!.y)
    await next.tap()
    await expect(page).toHaveURL('/?has_note=true&page=2')
    await expect(notice).toHaveCount(0)
  })
})
