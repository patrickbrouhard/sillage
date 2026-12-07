import type { APIRequestContext, Page } from '@playwright/test'
import { expect, test } from './fixtures'

/** Prépare les vraies routes de fiche et de note, ainsi qu’un fichier WebM si demandé. */
async function openChapters(page: Page, request: APIRequestContext, externalID: string, local = false) {
  const video = await (await request.post('/api/v1/videos', { data: { url: 'https://youtu.be/' + externalID } })).json()
  const sourceID = video.sources[0].id
  const noteURL = '/api/v1/videos/' + video.id + '/note'
  const chapterURL = '/api/v1/videos/' + video.id + '/sources/' + sourceID + '/chapters'
  await request.put(noteURL, { data: { expected_revision: 0, content_md: 'alpha omega' } })
  if (local) {
    const downloadURL = '/api/v1/videos/' + video.id + '/sources/' + sourceID + '/download'
    expect((await request.post(downloadURL)).status()).toBe(202)
    await expect.poll(async () => (await (await request.get(downloadURL)).json()).status).toBe('available')
  }
  await page.goto('/videos/' + video.id)
  const editor = page.getByRole('textbox', { name: 'Note Markdown' })
  await expect(editor).toHaveText('alpha omega')
  const trigger = page.getByRole('button', { name: 'Chapitres', exact: true })
  const panel = page.getByRole('dialog', { name: 'Chapitres', exact: true })
  return { editor, trigger, panel, chapterURL,
    readNote: async () => (await request.get(noteURL)).json(),
    destination: (ms: number) => 'sillage://videos/' + video.id + '/sources/' + sourceID + '?start_ms=' + ms,
  }
}

for (const local of [false, true]) {
  test('recette au clavier à 320 px avec ' + (local ? 'un fichier WebM réel' : 'YouTube simulé'), async ({ page, request }) => {
    await page.setViewportSize({ width: 320, height: 690 })
    const { editor, trigger, panel, readNote, destination } = await openChapters(
      page, request, 'trlpch' + (local ? 'local' : 'youtu'), local,
    )
    const media = page.locator('video')
    const position = () => local
      ? media.evaluate((element: HTMLVideoElement) => element.currentTime)
      : page.evaluate(() => window.youtubeTest.players.at(-1)!.position)
    if (local) {
      await expect.poll(() => media.evaluate((element: HTMLVideoElement) => element.readyState)).toBeGreaterThanOrEqual(2)
    } else {
      await expect(page.locator('.youtube-frame iframe')).toBeVisible()
      await expect(page.getByText('Chargement du lecteur YouTube…')).toHaveCount(0)
      await page.evaluate(() => window.youtubeTest.players.at(-1)!.emitState(2))
    }
    await page.getByRole('button', { name: 'Suivre la progression' }).click()
    await editor.click()
    await page.keyboard.press('Control+Home')
    for (let i = 0; i < 5; i++) await page.keyboard.press('Shift+ArrowRight')
    await trigger.focus()
    await page.keyboard.press('Enter')
    await expect(panel).toBeFocused()
    const discovery = panel.getByRole('button', { name: '0:12 Découverte', exact: true })
    await discovery.focus()
    await page.keyboard.press('Enter')
    await expect(discovery).toBeFocused()
    await expect(discovery).toHaveAttribute('aria-current', 'true')
    await expect.poll(position).toBe(12.5)
    expect((await readNote()).revision).toBe(1)
    const insert = panel.getByRole('button', { name: 'Insérer Installation [Linux] à 0:30 dans la note', exact: true })
    await insert.focus()
    await page.keyboard.press('Enter')
    await expect(panel).toBeHidden()
    await expect(editor).toBeFocused()
    expect(await position()).toBe(12.5)
    const inserted = 'alpha [0:30 — Installation \\[Linux\\]](' + destination(30250) + ') omega'
    await expect.poll(async () => (await readNote()).content_md).toBe(inserted)
    await page.keyboard.press('Control+z')
    await expect(editor).toHaveText('alpha omega')
    await page.keyboard.press('Control+Shift+Z')
    await expect.poll(async () => (await readNote()).content_md).toBe(inserted)
    // Édition du libellé et relecture après publication d’un autre chapitrage.
    await page.keyboard.press('Control+Home')
    for (let i = 0; i < 'alpha [0:30 — '.length; i++) await page.keyboard.press('ArrowRight')
    await page.keyboard.type('Mon ')
    await expect.poll(async () => (await readNote()).content_md).toBe(inserted.replace('Installation', 'Mon Installation'))
    const saved = await readNote()
    await trigger.click()
    const refresh = panel.getByRole('button', { name: 'Actualiser les chapitres' })
    await refresh.click()
    await expect(panel.getByRole('button', { name: '0:00 Nouvelle liste' })).toBeVisible()
    expect(await readNote()).toEqual(saved)
    await expect(refresh).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(trigger).toBeFocused()
    await page.getByRole('button', { name: 'Lecture', exact: true }).click()
    await trigger.click()
    await expect(panel.getByRole('button', { name: /Insérer/ })).toHaveCount(0)
    await panel.getByRole('button', { name: 'Fermer les chapitres' }).click()
    await expect(trigger).toBeFocused()
    await page.getByLabel('Lecture de la note').getByRole('button', { name: '0:30 — Mon Installation [Linux]' }).click()
    await expect.poll(position).toBe(30.25)
  })
}

test('chapitre actif, positions non admissibles, et bloc inséré en une seule annulation', async ({ page, request }) => {
  const { editor, trigger, panel, readNote, destination } = await openChapters(page, request, 'trlpchblock')
  await expect(page.locator('.youtube-frame iframe')).toBeVisible()
  await expect(page.getByText('Chargement du lecteur YouTube…')).toHaveCount(0)
  await page.getByRole('button', { name: 'Informations', exact: true }).click()
  await trigger.click()
  await expect(page.getByRole('dialog', { name: 'Informations vidéo' })).toBeHidden()
  const insertAll = panel.getByRole('button', { name: 'Insérer tous les chapitres dans la note' })
  await insertAll.click()
  await expect(panel.getByRole('alert')).toHaveText(/Choisissez un emplacement/)
  const active = panel.locator('[aria-current=true]')
  for (const [seconds, state, title] of [
    [0, 5, ''], [0, 2, 'Introduction'], [12.5, 2, 'Découverte'], [20, 2, ''], [30.25, 3, ''], [30.25, 2, 'Installation'],
  ] as const) {
    await page.evaluate(([seconds, state]) => {
      const current = window.youtubeTest.players.at(-1)!
      current.position = seconds
      current.emitState(state)
    }, [seconds, state])
    if (title) await expect(active).toContainText(title)
    else await expect(active).toHaveCount(0)
    await expect(insertAll).toBeFocused()
  }
  await page.keyboard.press('Escape')
  await editor.click()
  await page.keyboard.press('Control+End')
  await trigger.click()
  await insertAll.click()
  await expect(panel).toBeHidden()
  await expect(editor).toBeFocused()
  const block = 'alpha omega\n\n## Chapitres\n\n- [0:00](' + destination(0) + ') — Introduction\n' +
    '- [0:12](' + destination(12500) + ') — Découverte\n- [0:30](' + destination(30250) + ') — Installation \\[Linux\\]\n\n'
  await expect.poll(async () => (await readNote()).content_md).toBe(block)
  await page.keyboard.press('Control+z')
  await expect(editor).toHaveText('alpha omega')
})

test('liste longue, actualisation explicite, doublon ignoré et états vides', async ({ page, request }) => {
  await page.setViewportSize({ width: 320, height: 690 })
  await page.addInitScript(() => { window.youtubeTest = { players: [], autoReady: false, confirmPause: true } })
  const { trigger, panel, chapterURL, readNote } = await openChapters(page, request, 'trchbadzero')
  let calls = 0
  let respond: (() => void) | undefined
  await page.route('**' + chapterURL, async route => {
    const attempt = ++calls
    if (attempt === 2) await new Promise<void>(resolve => { respond = resolve })
    if (attempt === 1) return route.fulfill({ status: 502, json: { error: { code: 'metadata_fetch_failed' } } })
    if (attempt === 3) return route.fulfill({ json: { chapter_status: 'none', chapters: [] } })
    return route.fulfill({ json: { chapter_status: 'available', chapters: Array.from({ length: 60 }, (_, i) => ({
      start_ms: i * 1000, end_ms: (i + 1) * 1000, title: i === 0 ? null : 'Un titre assez long pour rester lisible sur une ligne ou plusieurs ' + i,
    })) } })
  })
  await trigger.click()
  const search = panel.getByRole('button', { name: 'Rechercher les chapitres' })
  await expect(search).toBeVisible()
  expect(calls).toBe(0)
  await search.click()
  await expect(panel.getByRole('alert')).toContainText('Réessayez')
  await search.click()
  await expect(search).toHaveAttribute('aria-disabled', 'true')
  await search.press('Enter')
  expect(calls).toBe(2)
  respond!()
  const first = panel.getByRole('button', { name: '0:00 Chapitre 1', exact: true })
  await first.click()
  await expect(panel.getByRole('alert')).toContainText('Navigation non effectuée')
  const list = panel.locator('ol')
  expect(await list.evaluate(element => element.scrollHeight > element.clientHeight)).toBe(true)
  const last = panel.getByRole('button', { name: /^0:59 Un titre/ })
  await last.focus()
  await expect(last).toBeInViewport()
  await expect(panel.getByRole('button', { name: 'Insérer tous les chapitres dans la note' })).toBeInViewport()
  await panel.getByRole('button', { name: 'Actualiser les chapitres' }).click()
  await expect(panel.getByText('Aucun chapitre fourni')).toBeVisible()
  expect((await readNote()).revision).toBe(1)
})

test('une réponse tardive de l’ancienne fiche laisse la nouvelle source intacte', async ({ page, request }) => {
  const alternate = await (await request.post('/api/v1/videos', { data: { url: 'https://youtu.be/trchbadlate' } })).json()
  const { trigger, panel, chapterURL, readNote } = await openChapters(page, request, 'trlpchdelay')
  let respond: (() => void) | undefined
  await page.route('**' + chapterURL, async route => {
    await new Promise<void>(resolve => { respond = resolve })
    // La requête du composant démonté peut déjà avoir été annulée côté navigateur.
    await route.fulfill({ json: { chapter_status: 'none', chapters: [] } }).catch(() => {})
  })
  await trigger.click()
  await panel.getByRole('button', { name: 'Actualiser les chapitres' }).click()
  await expect(panel.getByRole('button', { name: '0:12 Découverte', exact: true })).toBeVisible()
  await expect(panel.getByText('Recherche des chapitres en cours…')).toBeVisible()
  await expect.poll(() => Boolean(respond)).toBe(true)
  await page.getByRole('link', { name: 'Sillage, accueil' }).click()
  await page.locator('a[href="/videos/' + alternate.id + '"]').first().click()
  await trigger.click()
  respond!()
  await expect(panel.getByRole('button', { name: 'Rechercher les chapitres' })).toBeVisible()
  await expect(panel.getByText('Aucun chapitre fourni')).toHaveCount(0)
  expect((await readNote()).revision).toBe(1)
})

for (const name of ['Chapitres', 'Informations'] as const) {
  test('Échap revient à Images après une ouverture au clavier depuis ' + name, async ({ page, request }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await openChapters(page, request, name === 'Chapitres' ? 'trlpchimgch' : 'trlpchimgin')
    await expect(page.locator('.youtube-frame iframe')).toBeVisible()
    const trigger = page.getByRole('button', { name, exact: true })
    const label = name === 'Chapitres' ? name : 'Informations vidéo'
    const panel = page.getByRole('dialog', { name: label, exact: true })
    const imagesButton = page.getByRole('button', { name: 'Images', exact: true })
    const images = page.getByRole('dialog', { name: 'Images', exact: true })
    // Partir du déclencheur et effectuer chaque activation et déplacement au clavier.
    await trigger.focus()
    await page.keyboard.press('Enter')
    await expect(panel).toBeFocused()
    for (let steps = 0; steps < 24 && !await imagesButton.evaluate(el => el === document.activeElement); steps++) {
      await page.keyboard.press('Tab')
    }
    await expect(imagesButton).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(images).toBeVisible()
    await expect(images.getByRole('button', { name: 'Fermer Images' })).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(images).toHaveCount(0)
    await expect(page.locator('.player-information')).toHaveCount(0)
    await expect(imagesButton).toBeFocused()

    await trigger.focus()
    await page.keyboard.press('Enter')
    await expect(panel).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(panel).toHaveCount(0)
    await expect(trigger).toBeFocused()
  })
}

for (const status of ['available', 'none'] as const) {
  test('la recherche rend le focus à Actualiser après publication de ' + status, async ({ page, request }) => {
    const { trigger, panel, chapterURL } = await openChapters(page, request, status === 'available' ? 'trchbadfoca' : 'trchbadfocn')
    let calls = 0
    await page.route('**' + chapterURL, route => {
      if (++calls === 1) return route.fulfill({ status: 502, json: { error: { code: 'metadata_fetch_failed' } } })
      return route.fulfill({ json: {
        chapter_status: status, chapters: status === 'available' ? [{ start_ms: 0, end_ms: 1000, title: 'Intro' }] : [],
      } })
    })
    await trigger.press('Enter')
    const search = panel.getByRole('button', { name: 'Rechercher les chapitres' })
    await search.press('Enter')
    await expect(panel.getByRole('alert')).toBeVisible()
    await expect(search).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(search).toHaveCount(0)
    await expect(panel.getByRole('button', { name: 'Actualiser les chapitres' })).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(panel.getByRole('button', { name: 'Fermer les chapitres' })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(trigger).toBeFocused()
  })
}

test('une recherche lente respecte le déplacement du focus et la fermeture du panneau', async ({ page, request }) => {
  const { trigger, panel, chapterURL } = await openChapters(page, request, 'trchbadslow')
  let respond: (() => void) | undefined
  await page.route('**' + chapterURL, async route => {
    await new Promise<void>(resolve => { respond = resolve })
    await route.fulfill({ json: { chapter_status: 'none', chapters: [] } })
  })
  await trigger.press('Enter')
  const search = panel.getByRole('button', { name: 'Rechercher les chapitres' })
  await search.press('Enter')
  await expect.poll(() => Boolean(respond)).toBe(true)
  await page.keyboard.press('Shift+Tab')
  const close = panel.getByRole('button', { name: 'Fermer les chapitres' })
  await expect(close).toBeFocused()
  respond!()
  await expect(panel.getByText('Aucun chapitre fourni')).toBeVisible()
  await expect(close).toBeFocused()

  await page.keyboard.press('Shift+Tab')
  respond = undefined
  await page.keyboard.press('Enter')
  await expect.poll(() => Boolean(respond)).toBe(true)
  await page.keyboard.press('Escape')
  await expect(trigger).toBeFocused()
  const response = page.waitForResponse('**' + chapterURL)
  respond!()
  await response
  await expect(panel).toHaveCount(0)
  await expect(trigger).toBeFocused()
})

for (const name of ['Chapitres', 'Informations'] as const) {
  test('Échap ferme en priorité la modale des tags depuis ' + name, async ({ page, request }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await openChapters(page, request, name === 'Chapitres' ? 'trlpchtagsa' : 'trlpchtagsb')
    const trigger = page.getByRole('button', { name, exact: true })
    await trigger.press('Enter')
    await expect(page.getByRole('dialog', { name: name === 'Chapitres' ? name : 'Informations vidéo' })).toBeFocused()

    const tags = page.getByRole('button', { name: 'Ajouter des tags' })
    for (let steps = 0; steps < 24 && !await tags.evaluate(el => el === document.activeElement); steps++) {
      await page.keyboard.press('Shift+Tab')
    }
    await expect(tags).toBeFocused()
    await page.keyboard.press('Enter')
    const modal = page.getByRole('dialog', { name: 'Gérer les tags' })
    await expect(modal).toBeVisible()
    await expect(trigger).toHaveAttribute('aria-expanded', 'true')

    await page.keyboard.press('Escape')
    await expect(modal).toBeHidden()
    await expect(tags).toBeFocused()
    await expect(trigger).toHaveAttribute('aria-expanded', 'true')
  })
}

for (const chapter of [
  { title: 'What is Go?', markdown: 'What is Go?', time: '1:23', startMs: 83250, id: 'go' },
  { title: 'Installation [Linux]', markdown: 'Installation \\[Linux\\]', time: '0:30', startMs: 30250, id: 'lx' },
  { title: "What's new - Go 1.2 (beta): 100%!", markdown: "What's new - Go 1.2 (beta): 100%!", time: '1:30', startMs: 90000, id: 'pn' },
]) {
  test('ponctuation individuelle — ' + chapter.title, async ({ page, request }) => {
    const { editor, trigger, panel, readNote, destination } = await openChapters(page, request, 'trlpchpun' + chapter.id)
    await editor.click()
    await editor.press('Control+End')
    await trigger.click()
    await panel.getByRole('button', { name: 'Insérer ' + chapter.title + ' à ' + chapter.time + ' dans la note', exact: true }).click()
    await expect(editor).toBeFocused()
    const label = chapter.time + ' — ' + chapter.title
    await expect.poll(async () => (await readNote()).content_md).toBe(
      'alpha omega [' + chapter.time + ' — ' + chapter.markdown + '](' + destination(chapter.startMs) + ')',
    )
    await editor.press('Control+Home')
    if (chapter.id !== 'lx') await expect(editor.locator('.cm-temporal-reference')).toHaveText('◷' + label)
    await page.getByRole('button', { name: 'Lecture', exact: true }).click()
    await expect(page.getByText('Chargement du lecteur YouTube…')).toHaveCount(0)
    await page.getByLabel('Lecture de la note').getByRole('button', { name: label, exact: true }).click()
    expect(await page.evaluate(() => window.youtubeTest.players.at(-1)!.navigationCalls.at(-1)))
      .toEqual({ command: 'seek', seconds: chapter.startMs / 1000, allowSeekAhead: true })
  })
}

test('ponctuation groupée — What is Go? et les titres littéraux restent dans la liste', async ({ page, request }) => {
  const { editor, trigger, panel, readNote, destination } = await openChapters(page, request, 'trlpchpungp')
  await editor.click()
  await editor.press('Control+End')
  await trigger.click()
  await panel.getByRole('button', { name: 'Insérer tous les chapitres dans la note' }).click()
  const bullet = (time: string, startMs: number, title: string) => '- [' + time + '](' + destination(startMs) + ') — ' + title
  await expect.poll(async () => (await readNote()).content_md).toContain([
    bullet('0:30', 30250, 'Installation \\[Linux\\]'),
    bullet('1:23', 83250, 'What is Go?'),
    bullet('1:30', 90000, "What's new - Go 1.2 (beta): 100%!"),
  ].join('\n'))

  await page.getByRole('button', { name: 'Lecture', exact: true }).click()
  await expect(page.getByText('Chargement du lecteur YouTube…')).toHaveCount(0)
  const reading = page.getByLabel('Lecture de la note')
  const rows = reading.getByRole('listitem')
  await expect(rows).toHaveCount(5)
  await expect(reading.getByRole('link')).toHaveCount(0)
  await expect(reading.locator('em, strong, del, code, img')).toHaveCount(0)
  await expect(rows.nth(3)).toContainText('*Go* _test_ ~old~ `code` via <doc> &amp; [docs](https://example.test)')
  await expect(rows.nth(4)).toContainText('https://example.test www.example.test dev@example.test')
  for (const [index, time, title, seconds] of [
    [0, '0:30', 'Installation [Linux]', 30.25],
    [1, '1:23', 'What is Go?', 83.25],
  ] as const) {
    await expect(rows.nth(index)).toContainText('— ' + title)
    await expect(rows.nth(index).getByRole('button')).toHaveCount(1)
    await rows.nth(index).getByRole('button', { name: time, exact: true }).click()
    expect(await page.evaluate(() => window.youtubeTest.players.at(-1)!.navigationCalls.at(-1)))
      .toEqual({ command: 'seek', seconds, allowSeekAhead: true })
  }
})

test('échappement ciblé — soulignement intramot compact et délimiteurs littéraux', async ({ page, request }) => {
  const { editor, trigger, panel, readNote, destination } = await openChapters(page, request, 'trlpchintrw')
  const label = '1:23 — Comprendre snake_case'
  await editor.click()
  await editor.press('Control+End')
  await trigger.click()
  await panel.getByRole('button', { name: 'Insérer Comprendre snake_case à 1:23 dans la note', exact: true }).click()
  const first = 'alpha omega [' + label + '](' + destination(83250) + ')'
  await expect.poll(async () => (await readNote()).content_md).toBe(first)
  await editor.press('Control+Home')
  await expect(editor.locator('.cm-temporal-reference')).toHaveText('◷' + label)

  await editor.press('Control+End')
  await trigger.click()
  await panel.getByRole('button', { name: 'Insérer _test_ à 1:30 dans la note', exact: true }).click()
  await expect.poll(async () => (await readNote()).content_md)
    .toBe(first + ' [1:30 — \\_test\\_](' + destination(90000) + ')')

  await page.getByRole('button', { name: 'Lecture', exact: true }).click()
  await expect(page.getByText('Chargement du lecteur YouTube…')).toHaveCount(0)
  const reading = page.getByLabel('Lecture de la note')
  const literal = reading.getByRole('button', { name: '1:30 — _test_', exact: true })
  await expect(literal).toBeVisible()
  await expect(literal.locator('em')).toHaveCount(0)
  await reading.getByRole('button', { name: label, exact: true }).click()
  expect(await page.evaluate(() => window.youtubeTest.players.at(-1)!.navigationCalls.at(-1)))
    .toEqual({ command: 'seek', seconds: 83.25, allowSeekAhead: true })
})

test('échappement ciblé — le domaine internationalisé du sommaire reste littéral', async ({ page, request }) => {
  const { editor, trigger, panel } = await openChapters(page, request, 'trlpchintl1')
  await editor.click()
  await editor.press('Control+End')
  await trigger.click()
  await panel.getByRole('button', { name: 'Insérer tous les chapitres dans la note' }).click()
  await page.getByRole('button', { name: 'Lecture', exact: true }).click()
  await expect(page.getByText('Chargement du lecteur YouTube…')).toHaveCount(0)

  const row = page.getByLabel('Lecture de la note').getByRole('listitem').filter({ hasText: 'Site https://école.fr' })
  // Lire le texte après le contrôle temporel, dont le libellé d'aide est masqué visuellement.
  await expect(row).toBeVisible()
  expect(await row.evaluate(element => {
    const title = document.createRange()
    title.setStartAfter(element.querySelector(':scope > span')!)
    title.setEndAfter(element.lastChild!)
    return title.toString()
  })).toBe(' — Site https://école.fr')
  await expect(row.getByRole('link')).toHaveCount(0)
  await expect(row.getByRole('button')).toHaveCount(1)
  await row.getByRole('button', { name: '1:50', exact: true }).click()
  expect(await page.evaluate(() => window.youtubeTest.players.at(-1)!.navigationCalls.at(-1)))
    .toEqual({ command: 'seek', seconds: 110.125, allowSeekAhead: true })
})
