import type { APIRequestContext, Page } from '@playwright/test'
import { test, expect, libraryPage } from './fixtures'

/** Chaque scénario possède sa vidéo afin de ne pas supprimer les fixtures partagées. */
async function openVideo(page: Page, request: APIRequestContext, external: string) {
  const { repeatEachIndex, retry } = test.info()
  const fixtureID = repeatEachIndex || retry ? external + '-' + repeatEachIndex + '-' + retry : external
  const response = await request.post('/api/v1/videos', { data: { url: 'https://youtu.be/' + fixtureID } })
  expect(response.status()).toBe(201)
  const video = await response.json()
  expect(video.sources[0].external_id).toBe(fixtureID)
  const saved = await request.put(`/api/v1/videos/${video.id}/note`, { data: { content_md: 'Texte initial', expected_revision: 0 } })
  expect(saved.ok()).toBeTruthy()
  await page.goto('/videos/' + video.id)
  await expect(page.getByRole('textbox', { name: 'Note Markdown' })).toContainText('Texte initial')
  return video
}

/** Ouvre la confirmation placée à la fin du panneau Informations. */
async function confirmDialog(page: Page) {
  await page.getByRole('tab', { name: 'Informations', exact: true }).click()
  await page.getByRole('button', { name: 'Supprimer la vidéo', exact: true }).click()
  await expect(page.getByRole('dialog', { name: 'Supprimer définitivement cette vidéo ?' })).toBeVisible()
}

test('suppression réelle, absence des connaissances et idempotence', async ({ page, request }) => {
  const video = await openVideo(page, request, 'trdelvid001')
  const prefix = `/api/v1/videos/${video.id}`
  await request.post(prefix + '/tags', { data: { names: ['tag-conserve-suppression'] } })
  await request.post(prefix + `/sources/${video.sources[0].id}/transcript`)
  await request.put(prefix + `/sources/${video.sources[0].id}/playback-progress`, { data: { position_ms: 1250 } })
  await confirmDialog(page)
  await expect(page.getByRole('dialog')).toContainText('irréversible')
  await page.getByRole('button', { name: 'Supprimer définitivement', exact: true }).click()
  await expect(page).toHaveURL('/')
  await expect(page.getByRole('status').filter({ hasText: 'Vidéo supprimée définitivement.' })).toBeVisible()
  for (const suffix of ['', '/note', '/assets']) expect((await request.get(prefix + suffix)).status()).toBe(404)
  expect((await request.delete(prefix)).status()).toBe(204)
  expect(await (await request.get('/api/v1/tags')).text()).toContain('tag-conserve-suppression')
  await expect(page.getByRole('dialog', { name: 'Quitter la note ?' })).toHaveCount(0)
})

test('annuler conserve le brouillon et Undo sans écriture causée par le dialogue', async ({ page, request }) => {
  await openVideo(page, request, 'trdelvid002')
  await page.clock.install()
  const editor = page.getByRole('textbox', { name: 'Note Markdown' })
  await editor.fill('Brouillon à conserver')
  await confirmDialog(page)
  await expect(page.getByRole('dialog')).toContainText('brouillon local')
  await page.getByRole('button', { name: 'Annuler', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Supprimer la vidéo', exact: true })).toBeFocused()
  await page.getByRole('tab', { name: 'Note', exact: true }).click()
  await expect(editor).toContainText('Brouillon à conserver')
  await editor.focus()
  await page.keyboard.press('Control+z')
  await expect(editor).toContainText('Texte initial')
})

test('refus occupé reprend la même session et son autosauvegarde', async ({ page, request }) => {
  const video = await openVideo(page, request, 'trdelvid003')
  await page.clock.install()
  await page.route(`**/api/v1/videos/${video.id}`, async route => {
    if (route.request().method() === 'DELETE') await route.fulfill({ status: 409, json: { error: { code: 'video_busy' } } })
    else await route.continue()
  })
  const editor = page.getByRole('textbox', { name: 'Note Markdown' })
  await editor.fill('Brouillon après refus')
  await confirmDialog(page)
  await page.getByRole('button', { name: 'Supprimer définitivement', exact: true }).click()
  await expect(page.getByRole('alert')).toContainText('Vidéo occupée')
  await page.getByRole('button', { name: 'Annuler', exact: true }).click()
  await page.getByRole('tab', { name: 'Note', exact: true }).click()
  await expect(editor).toContainText('Brouillon après refus')
  await page.clock.runFor(2100)
  await expect.poll(async () => (await (await request.get(`/api/v1/videos/${video.id}/note`)).json()).content_md).toBe('Brouillon après refus')
})

test('réponse perdue conserve le brouillon et suspend les PUT jusqu’à réconciliation', async ({ page, request }) => {
  const video = await openVideo(page, request, 'trdelvid004')
  await page.clock.install()
  let deletes = 0
  let writes = 0
  await page.route(`**/api/v1/videos/${video.id}/note`, async route => {
    if (route.request().method() === 'PUT') writes++
    await route.continue()
  })
  await page.route(`**/api/v1/videos/${video.id}`, async route => {
    if (route.request().method() !== 'DELETE') return route.continue()
    deletes++
    if (deletes === 1) { await route.fetch(); await route.abort('failed') }
    else await route.continue()
  })
  await page.getByRole('textbox', { name: 'Note Markdown' }).fill('Brouillon incertain')
  await confirmDialog(page)
  await page.getByRole('button', { name: 'Supprimer définitivement', exact: true }).click()
  await expect(page.getByRole('alert')).toContainText('Réponse incertaine')
  await expect(page.getByRole('button', { name: 'Annuler', exact: true })).toBeDisabled()
  await page.clock.runFor(25_000)
  expect(writes).toBe(0)
  expect((await request.get(`/api/v1/videos/${video.id}`)).status()).toBe(404)
  await page.getByRole('button', { name: 'Vérifier et réessayer' }).click()
  await expect(page).toHaveURL('/')
  expect(deletes).toBe(2)
  expect(writes).toBe(0)
})

test('purge incomplète visible après rechargement et réessayable sans recréer la vidéo', async ({ page, request }) => {
  const video = await openVideo(page, request, 'trdelvid005')
  let calls = 0
  await page.route(`**/api/v1/videos/${video.id}`, async route => {
    if (route.request().method() !== 'DELETE') return route.continue()
    calls++
    await route.fetch()
    if (calls === 1) await route.fulfill({ status: 202, json: { status: 'purge_pending' } })
    else await route.fulfill({ status: 204 })
  })
  await confirmDialog(page)
  await page.getByRole('button', { name: 'Supprimer définitivement', exact: true }).click()
  await expect(page).toHaveURL('/')
  await expect(page.getByRole('complementary', { name: 'Résultat de suppression' })).toContainText('nettoyage des fichiers reste à terminer')
  await page.reload()
  await page.getByRole('button', { name: 'Réessayer le nettoyage' }).click()
  await expect(page.getByRole('complementary', { name: 'Résultat de suppression' })).toContainText('Vidéo supprimée définitivement.')
  expect(calls).toBe(2)
})

test('sauvegarde en vol terminée avant DELETE, sans flush de navigation supplémentaire', async ({ page, request }) => {
  const video = await openVideo(page, request, 'trdelvid006')
  let release!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  let writes = 0
  let deletes = 0
  await page.route(`**/api/v1/videos/${video.id}/note`, async route => {
    if (route.request().method() === 'PUT') { writes++; await gate }
    await route.continue()
  })
  await page.route(`**/api/v1/videos/${video.id}`, async route => {
    if (route.request().method() === 'DELETE') deletes++
    await route.continue()
  })
  await page.getByRole('textbox', { name: 'Note Markdown' }).fill('En vol')
  await page.keyboard.press('Control+s')
  await expect.poll(() => writes).toBe(1)
  await confirmDialog(page)
  await page.getByRole('button', { name: 'Supprimer définitivement', exact: true }).click()
  await expect(page.getByText('Suppression en cours…', { exact: true })).toBeVisible()
  expect(deletes).toBe(0)
  release()
  await expect(page).toHaveURL('/')
  expect(writes).toBe(1)
  expect(deletes).toBe(1)
})

test('un conflit de note ne contraint pas à sauvegarder avant la destruction', async ({ page, request }) => {
  const video = await openVideo(page, request, 'trdelvid007')
  await request.put(`/api/v1/videos/${video.id}/note`, { data: { content_md: 'Autre onglet', expected_revision: 1 } })
  await page.getByRole('textbox', { name: 'Note Markdown' }).fill('Conflit local')
  await page.keyboard.press('Control+s')
  await expect(page.getByRole('region', { name: 'Résolution du conflit' })).toBeVisible()
  await confirmDialog(page)
  await page.getByRole('button', { name: 'Supprimer définitivement', exact: true }).click()
  await expect(page).toHaveURL('/')
})

test('lecture locale déchargée et point de reprise non réémis après suppression', async ({ page, request }) => {
  const video = await openVideo(page, request, 'trlpdel0008')
  const prefix = `/api/v1/videos/${video.id}`
  const source = prefix + `/sources/${video.sources[0].id}`
  await request.post(source + '/download')
  await expect.poll(async () => (await (await request.get(source + '/download')).json()).status).toBe('available')
  await page.reload()
  await expect(page.getByRole('button', { name: 'Local', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.locator('video')).toBeVisible()
  let deleting = false
  let lateWrites = 0
  await page.route('**/playback-progress', async route => {
    if (deleting && route.request().method() === 'PUT') lateWrites++
    await route.continue()
  })
  await page.route('**' + prefix, async route => {
    if (route.request().method() === 'DELETE') deleting = true
    await route.continue()
  })
  await confirmDialog(page)
  await page.getByRole('button', { name: 'Supprimer définitivement', exact: true }).click()
  await expect(page).toHaveURL('/')
  expect(lateWrites).toBe(0)
})

test('DELETE exige une session et le jeton CSRF', async ({ playwright, request, baseURL }) => {
  const video = await (await request.post('/api/v1/videos', { data: { url: 'https://youtu.be/trdelvid009' } })).json()
  const anonymous = await playwright.request.newContext({ baseURL, storageState: { cookies: [], origins: [] } })
  expect((await anonymous.delete('/api/v1/videos/' + video.id)).status()).toBe(401)
  await anonymous.dispose()
  const withoutCSRF = await playwright.request.newContext({ baseURL, storageState: 'tests/.auth/state.json' })
  expect((await withoutCSRF.delete('/api/v1/videos/' + video.id)).status()).toBe(403)
  await withoutCSRF.dispose()
  expect((await request.get('/api/v1/videos/' + video.id)).status()).toBe(200)
})

for (const mobile of [false, true]) {
  test('confirmation accessible sans débordement : ' + (mobile ? 'mobile' : 'desktop'), async ({ page, request }, info) => {
    if (mobile) await page.setViewportSize({ width: 390, height: 844 })
    await page.emulateMedia({ colorScheme: mobile ? 'dark' : 'light' })
    await openVideo(page, request, mobile ? 'trdelvid011' : 'trdelvid010')
    await confirmDialog(page)
    await expect(page.getByRole('button', { name: 'Annuler', exact: true })).toBeFocused()
    const bounds = await page.getByRole('dialog').boundingBox()
    expect(bounds!.x).toBeGreaterThanOrEqual(0)
    expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(page.viewportSize()!.width)
    await page.screenshot({ path: info.outputPath('confirmation.png') })
    await page.keyboard.press('Escape')
    await expect(page.getByRole('dialog')).not.toBeVisible()
    await expect(page.getByRole('button', { name: 'Supprimer la vidéo', exact: true })).toBeFocused()
  })
}

test('un refus après une réponse perdue ne relance pas l’autosauvegarde', async ({ page, request }) => {
  const video = await openVideo(page, request, 'trdelvid012')
  await page.clock.install()
  let calls = 0
  let writes = 0
  await page.route(`**/api/v1/videos/${video.id}/note`, async route => {
    if (route.request().method() === 'PUT') writes++
    await route.continue()
  })
  await page.route(`**/api/v1/videos/${video.id}`, async route => {
    if (route.request().method() !== 'DELETE') return route.continue()
    calls++
    if (calls === 1) await route.abort('failed')
    else if (calls === 2) await route.fulfill({ status: 409, json: { error: { code: 'video_busy' } } })
    else await route.continue()
  })
  await page.getByRole('textbox', { name: 'Note Markdown' }).fill('À protéger')
  await confirmDialog(page)
  await page.getByRole('button', { name: 'Supprimer définitivement', exact: true }).click()
  await page.getByRole('button', { name: 'Vérifier et réessayer' }).click()
  await expect(page.getByRole('button', { name: 'Annuler', exact: true })).toBeDisabled()
  await page.clock.runFor(25_000)
  expect(writes).toBe(0)
  await page.getByRole('button', { name: 'Vérifier et réessayer' }).click()
  await expect(page).toHaveURL('/')
})

test('suppression depuis une carte conserve les critères et corrige une dernière page vide', async ({ page, request }) => {
  await page.setViewportSize({ width: 375, height: 800 })
  const video = await openVideo(page, request, 'trdelvidLibraryV2')
  const remaining = Array.from({ length: 24 }, (_, i) => ({ ...video, id: 1_000_000 + i }))
  let deleted = false
  await page.route('**/api/v1/videos/' + video.id, async route => {
    if (route.request().method() !== 'DELETE') return route.continue()
    const result = await route.fetch()
    deleted = result.status() === 204
    return route.fulfill({ response: result })
  })
  await page.route('**/api/v1/library*', async route => {
    const number = Number(new URL(route.request().url()).searchParams.get('page') ?? 1)
    const items = deleted && number === 1 ? remaining : deleted ? [] : [video]
    await route.fulfill({ json: libraryPage(items, number, deleted ? 24 : 25) })
  })
  await page.goto('/?has_note=true&sort=oldest&page=2')
  await page.locator('.video-card .card-link').click()
  await expect(page).toHaveURL('/videos/' + video.id)
  await confirmDialog(page)
  await page.getByRole('button', { name: 'Supprimer définitivement', exact: true }).click()
  await expect(page).toHaveURL('/?has_note=true&sort=oldest')
  await expect(page.getByRole('status').filter({ hasText: 'Vidéo supprimée définitivement.' })).toBeVisible()
  expect((await request.get('/api/v1/videos/' + video.id)).status()).toBe(404)
  const anchor = page.locator('#library-video-1000007')
  await anchor.evaluate(element => window.scrollTo(0, window.scrollY + element.getBoundingClientRect().top + 18))
  const top = await anchor.evaluate(element => Math.round(element.getBoundingClientRect().top))
  await anchor.getByRole('link', { name: /^Consulter/ }).click()
  await expect(page).toHaveURL('/videos/1000007')
  await page.goBack()
  await expect.poll(() => anchor.evaluate(element => Math.round(element.getBoundingClientRect().top))).toBe(top)
})

/** Permet de libérer séparément les lectures et la réponse du deuxième DELETE. */
function deletionBarrier() {
  let release!: () => void
  const wait = new Promise<void>(resolve => { release = resolve })
  return { wait, release }
}

for (const outcome of ['avant', '204', '202', '500', 'départ', 'chargement'] as const) {
  test('C1 · réessai de nettoyage et correction de page : ' + outcome, async ({ page, request }) => {
    const query = '/?has_note=true&sort=oldest&autre=conservé'
    const resultURL = '/?has_note=true&sort=oldest&autre=conserv%C3%A9'
    const video = await openVideo(page, request, 'trc1purge-' + outcome)
    const grid = deletionBarrier()
    const destination = deletionBarrier()
    const retry = deletionBarrier()
    const started = deletionBarrier()
    const finished = deletionBarrier()
    const responseStatus = outcome === '202' ? 202 : outcome === '500' ? 500 : 204
    let deletes = 0
    let interrupted = false
    page.on('requestfailed', req => {
      if (req.method() === 'DELETE' && deletes === 2) interrupted = true
    })
    await page.route('**/api/v1/videos/' + video.id, async route => {
      if (route.request().method() !== 'DELETE') return route.continue()
      deletes++
      if (deletes === 1) return route.fulfill({ status: 202, json: { status: 'purge_pending' } })
      started.release()
      await retry.wait
      await route.fulfill({ status: responseStatus, ...(responseStatus === 202 ? { json: { status: 'purge_pending' } }
        : responseStatus === 500 ? { json: { error: { code: 'internal_error' } } } : {}) })
    })
    page.on('requestfinished', req => {
      if (req.method() === 'DELETE' && deletes === 2) finished.release()
    })
    await page.route('**/api/v1/library*', async route => {
      const number = Number(new URL(route.request().url()).searchParams.get('page') ?? 1)
      if (deletes && number === 2) await grid.wait
      if (deletes && number === 1 && outcome === 'chargement') await destination.wait
      const items = deletes ? [] : number === 2 ? [video] : []
      return route.fulfill({ json: libraryPage(items, number, deletes ? 24 : 25) })
    })
    await page.goto(query + '&page=2')
    const pageTwo = new URL(page.url()).search
    await page.locator('.card-link').click()
    await confirmDialog(page)
    await page.getByRole('button', { name: 'Supprimer définitivement', exact: true }).click()
    await expect(page).toHaveURL('/' + pageTwo)
    const retryButton = page.getByRole('button', { name: 'Réessayer le nettoyage', exact: true })
    const busy = page.getByRole('button', { name: 'Nettoyage en cours…', exact: true })
    const success = page.getByText('Vidéo supprimée définitivement.', { exact: true })
    await retryButton.click()
    await started.wait
    const historyLength = await page.evaluate(() => history.length)

    if (outcome === 'avant') {
      await page.clock.install()
      retry.release()
      await finished.wait
      await expect(success).toBeVisible()
      await page.clock.fastForward(3_000)
    }
    grid.release()
    await expect(page).toHaveURL(resultURL)
    expect(await page.evaluate(() => history.length)).toBe(historyLength)

    if (outcome === 'avant') {
      await expect(success).toBeVisible()
      await page.clock.fastForward(2_001)
      await expect(success).toHaveCount(0)
    } else {
      await expect(busy).toBeDisabled()
      await busy.evaluate((button: HTMLButtonElement) => { button.click(); button.click() })
      expect(deletes).toBe(2)
      if (outcome === 'départ') {
        await page.getByRole('link', { name: 'Ajouter une vidéo' }).click()
        await expect(page).toHaveURL('/videos/new')
        await page.goBack()
        await expect(page).toHaveURL(resultURL)
        await expect(retryButton).toBeEnabled()
      }
      retry.release()
      await finished.wait
      expect(interrupted).toBe(false)
      if (outcome === 'départ' || responseStatus !== 204) {
        await expect(retryButton).toBeEnabled()
        await expect(success).toHaveCount(0)
        if (responseStatus === 500) await expect(page.getByRole('alert')).toContainText('la vidéo reste supprimée')
      } else {
        await expect(success).toBeVisible()
        if (outcome === 'chargement') await expect(page.getByText('Chargement de la bibliothèque…')).toBeVisible()
      }
    }
    destination.release()
    await expect(page).toHaveURL(resultURL)
    expect(deletes).toBe(2)
    if (outcome === 'départ' || responseStatus !== 204) {
      await page.reload()
      await expect(retryButton).toBeEnabled()
    } else {
      await page.goBack()
      await expect(page).toHaveURL('/' + pageTwo)
      await page.goForward()
      await expect(page).toHaveURL(resultURL)
      await expect(success).toHaveCount(0)
      await page.reload()
      await expect(success).toHaveCount(0)
      await expect(retryButton).toHaveCount(0)
    }
  })
}

for (const scenario of [
  { width: 1440, height: 900, theme: 'light', status: 204, keep: true },
  { width: 375, height: 800, theme: 'dark', status: 202, keep: false },
  { width: 320, height: 420, theme: 'light', status: 202, keep: true },
  { width: 1440, height: 720, theme: 'dark', status: 202, keep: false },
  { width: 375, height: 800, theme: 'light', status: 204, keep: true },
  { width: 320, height: 420, theme: 'dark', status: 204, keep: false },
] as const) {
  const name = scenario.width + '-' + scenario.theme + '-' + scenario.status
  test('C2 · notification et repère après un retour profond : ' + name, async ({ page, request }) => {
    await page.setViewportSize({ width: scenario.width, height: scenario.height })
    await page.emulateMedia({ colorScheme: scenario.theme })
    const video = await openVideo(page, request, 'trc2notice-' + name)
    const cards = Array.from({ length: 24 }, (_, i) => ({ ...video, id: i === 17 ? video.id : 1_000_000 + i }))
    // À 1440 px, la carte 17 est en cinquième rangée. Sur mobile, elle est bien après le premier écran.
    const anchorIndex = scenario.width === 1440 ? 16 : scenario.keep ? 16 : 17
    const anchor = page.locator('#library-video-' + cards[anchorIndex].id)
    const grid = deletionBarrier()
    const retryGate = deletionBarrier()
    const failure = deletionBarrier()
    let deletes = 0
    await page.route('**/api/v1/library*', async route => {
      if (deletes) await grid.wait
      const items = deletes
        ? cards.filter((_, i) => i !== 17 && (scenario.keep || i !== anchorIndex))
        : cards
      await route.fulfill({ json: libraryPage(items) })
    })
    await page.route('**/api/v1/videos/' + video.id, async route => {
      if (route.request().method() !== 'DELETE') return route.continue()
      deletes++
      if (deletes === 1) return route.fulfill({ status: scenario.status,
        ...(scenario.status === 202 ? { json: { status: 'purge_pending' } } : {}),
      })
      if (deletes === 2) {
        await failure.wait
        return route.fulfill({ status: 500 })
      }
      await retryGate.wait
      await route.fulfill({ status: 204 })
    })
    await page.goto('/?has_note=true&sort=oldest')
    // Garder le lien de la vidéo à supprimer dans le viewport sans déplacer le repère au clic.
    await anchor.evaluate((element, offset) => scrollTo(0, scrollY + element.getBoundingClientRect().top + offset),
      scenario.height === 420 ? 140 : 18)
    const y = await page.evaluate(() => scrollY)
    const top = await anchor.evaluate(element => Math.round(element.getBoundingClientRect().top))
    expect(y).toBeGreaterThan(scenario.height)
    const link = page.locator('#library-video-' + video.id + ' .card-link')
    await expect(link).toBeInViewport()
    await link.click()
    await confirmDialog(page)
    const time = new Date('2026-03-15T12:00:00Z')
    await page.clock.install({ time })
    await page.clock.pauseAt(new Date(time.getTime() + 1_000))
    await page.getByRole('button', { name: 'Supprimer définitivement', exact: true }).click()
    const notice = page.getByRole('complementary', { name: 'Résultat de suppression' })
    await expect(notice).toBeVisible()
    await expect(page.getByText('Chargement de la bibliothèque…')).toBeVisible()
    grid.release()
    await expect(page.locator('.video-grid article')).toHaveCount(scenario.keep || anchorIndex === 17 ? 23 : 22)
    if (scenario.keep) {
      await expect.poll(() => anchor.evaluate(element => Math.round(element.getBoundingClientRect().top))).toBe(top)
    } else {
      await expect(anchor).toHaveCount(0)
      await expect.poll(() => page.evaluate(() => scrollY)).toBe(y)
    }
    const restored = await page.evaluate(() => scrollY)
    await expect(notice.getByRole('status')).toBeInViewport({ ratio: 0.9 })
    const retryButton = notice.getByRole('button', { name: 'Réessayer le nettoyage', exact: true })
    if (scenario.status === 202) await expect(retryButton).toBeInViewport({ ratio: 0.9 })
    if (scenario.status === 202) {
      await page.reload()
      await expect.poll(() => page.evaluate(() => scrollY)).toBe(restored)
      await expect(retryButton).toBeInViewport({ ratio: 0.9 })
    }
    console.log(JSON.stringify({ scenario: name, y, top, restored, notice: await notice.boundingBox() }))
    await page.screenshot({ path: 'test-results/library-c1-c2/notification-' + name + '.png' })
    if (scenario.status === 202) {
      await retryButton.focus()
      await retryButton.press('Enter')
      await expect(notice.getByRole('button', { name: 'Nettoyage en cours…' })).toBeFocused()
      failure.release()
      await expect(notice.getByRole('alert')).toBeInViewport({ ratio: 0.9 })
      await expect(retryButton).toBeFocused()
      expect(await page.evaluate(() => scrollY)).toBe(restored)
      if (scenario.width === 320) {
        await page.screenshot({ path: 'test-results/library-c1-c2/notification-320-light-erreur.png' })
      }
      await retryButton.press('Enter')
      retryGate.release()
      await expect(notice.getByRole('status')).toHaveText('Vidéo supprimée définitivement.')
      await expect(page.locator('main')).toBeFocused()
      await expect(retryButton).toHaveCount(0)
      await expect(notice.getByRole('status')).toBeInViewport({ ratio: 0.9 })
    }
    expect(await page.evaluate(() => scrollY)).toBe(restored)
    const focusBeforeExpiry = await page.evaluateHandle(() => document.activeElement)
    await page.clock.fastForward(4_999)
    await expect(notice.getByRole('status')).toBeInViewport({ ratio: 0.9 })
    await page.clock.fastForward(2)
    await expect(notice).toHaveCount(0)
    expect(await page.evaluate(() => scrollY)).toBe(restored)
    expect(await page.evaluate(element => document.activeElement === element, focusBeforeExpiry)).toBe(true)
  })
}
