import { readFileSync } from 'node:fs'
import { parseTemporalReference } from '../src/temporalReference'
import { parseCalloutHeader } from '../src/calloutHeader'
import { test, expect } from '@playwright/test'

test('crée et révoque une clé sans exposer à nouveau son secret', async ({ page }) => {
 await page.goto('/settings/api-keys')
 await page.getByRole('button',{name:'Nouvelle clé'}).click()
 await page.getByLabel('Nom',{exact:true}).fill('Playwright')
 await page.getByLabel('Sans expiration').check()
 await page.getByRole('button', { name: 'Créer une clé', exact: true }).click()
 const secret = page.locator('code')
 await expect(secret).toContainText('sil_')
 const value = await secret.textContent()
 await page.getByRole('button', { name: 'Fermer le secret' }).click()
 await page.reload()
 await expect(page.getByText(value!, { exact: true })).toHaveCount(0)
 const row = page.locator('li').filter({ has: page.getByText('Playwright', { exact: true }) })
 page.once('dialog', dialog => dialog.accept())
 await row.getByRole('button',{name:'Actions pour Playwright'}).click()
 await row.getByRole('button', { name: 'Révoquer', exact: true }).click()
 await expect(row.getByText('Révoquée', { exact: true })).toBeVisible()
})


test('une réponse perdue ne recrée pas la clé et permet sa révocation', async ({ page }) => {
 await page.goto('/settings/api-keys')
 let creates = 0
 await page.route('**/api/v1/api-keys', async route => {
  if (route.request().method() !== 'POST') { await route.continue(); return }
  creates++
  await route.fetch()
  await route.abort('failed')
 })
 await page.getByRole('button',{name:'Nouvelle clé'}).click()
 await page.getByLabel('Nom',{exact:true}).fill('Réponse perdue')
 await page.getByLabel('Sans expiration').check()
 await page.getByRole('button', { name: 'Créer une clé', exact: true }).click()
 await expect(page.getByRole('alert')).toContainText('Résultat non confirmé')
 await page.getByRole('button',{name:'Annuler'}).click()
 await page.getByRole('button', { name: 'Actualiser', exact: true }).click()
 await expect(page.getByText('Réponse perdue', { exact: true })).toBeVisible()
 expect(creates).toBe(1)
 await expect(page.locator('code')).toHaveCount(0)
})


test('écarte un secret reçu après verrouillage et reste lisible sur mobile', async ({ page }) => {
 await page.setViewportSize({ width: 375, height: 812 })
 await page.goto('/settings/api-keys')
 let release!: () => void
 let accepted!: () => void
 const saved = new Promise<void>(resolve => { accepted = resolve })
 const held = new Promise<void>(resolve => { release = resolve })
 await page.route('**/api/v1/api-keys', async route => {
  if (route.request().method() !== 'POST') { await route.continue(); return }
  const response = await route.fetch()
  accepted()
  await held
  await route.fulfill({ response })
 })
 await page.getByRole('button',{name:'Nouvelle clé'}).click()
 await page.getByLabel('Nom',{exact:true}).fill('Réponse tardive')
 await page.getByLabel('Sans expiration').check()
 expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
 await page.getByRole('button', { name: 'Créer une clé', exact: true }).click()
 await saved
 await page.route('**/api/v1/auth/session', route => route.fulfill({ json: { authenticated: false, methods: 'local', csrf_token: 'expired' } }))
 await page.evaluate(() => window.dispatchEvent(new Event('focus')))
 await expect(page.getByRole('heading', { name: 'Reconnectez-vous à Sillage' })).toBeVisible()
 release()
 await expect(page.getByRole('dialog',{name:'Nouvelle clé'})).toHaveCount(0)
 await expect(page.locator('code')).toHaveCount(0)
})


for (const phase of ['visible', 'pending'] as const) {
 test(`une sonde de session inchangée conserve le secret ${phase}`, async ({ page }) => {
  await page.goto('/settings/api-keys')
  let release!: () => void
  let accepted!: () => void
  const saved = new Promise<void>(resolve => { accepted = resolve })
  const held = new Promise<void>(resolve => { release = resolve })
  if (phase === 'pending') await page.route('**/api/v1/api-keys', async route => {
   if (route.request().method() !== 'POST') { await route.continue(); return }
   const response = await route.fetch()
   accepted()
   await held
   await route.fulfill({ response })
  })
  await page.getByRole('button',{name:'Nouvelle clé'}).click()
 await page.getByLabel('Nom',{exact:true}).fill(`Sonde ${phase}`)
  await page.getByLabel('Sans expiration').check()
  await page.getByRole('button', { name: 'Créer une clé', exact: true }).click()
  if (phase === 'pending') await saved
  else await expect(page.locator('code')).toContainText('sil_')
  const probe = page.waitForResponse('**/api/v1/auth/session')
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  await (await probe).finished()
  // Attendre la publication React avant de libérer la réponse de création.
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
  if (phase === 'pending') release()
  await expect(page.getByRole('dialog',{name:'Clé créée'})).toBeVisible()
  await expect(page.locator('code')).toContainText('sil_')
  // Un autre cookie, même sans verrouillage intermédiaire, invalide le secret.
  await page.route('**/api/v1/auth/session', async route => {
   const response = await route.fetch()
   const body = await response.json()
   await route.fulfill({ json: { ...body, csrf_token: 'another-session' } })
  })
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  await expect(page.locator('code')).toHaveCount(0)
 })
}

test('confirme le profil enrichissement puis émet une clé limitée à la création des notes', async ({page})=>{
 await page.goto('/settings/api-keys')
 await page.getByRole('button',{name:'Nouvelle clé'}).click()
 await page.getByLabel('Nom',{exact:true}).fill('Agent de classement')
 await page.getByLabel('Sans expiration').check()
 await page.getByRole('radio',{name:/Enrichissement/}).check()
 await expect(page.getByLabel('Mot de passe',{exact:true})).toHaveCount(0)
 await page.getByRole('button',{name:'Continuer'}).click()
 await expect(page.getByRole('dialog')).not.toContainText('Remplacer les notes existantes')
 await page.getByLabel('Mot de passe',{exact:true}).fill('sillage test password phrase')
 await page.getByRole('button',{name:'Confirmer et créer'}).click()
 await expect(page.locator('code')).toContainText('sil_')
 const row=page.locator('li').filter({hasText:'Agent de classement'})
 await page.getByRole('button',{name:'Fermer le secret'}).click()
 await expect(row).toContainText('Enrichissement')
 await row.getByRole('button',{name:'Actions pour Agent de classement'}).click()
 await page.getByRole('button',{name:'Voir les permissions'}).click()
 await expect(page.getByRole('dialog')).toContainText('Créer des notes')
 await expect(page.getByRole('dialog')).not.toContainText('Remplacer les notes existantes')
})

test('les exemples annoncés par save_note sont navigables dans Sillage', ()=>{
 const help = readFileSync('../internal/adapter/mcp/note_syntax.md','utf8')
 const uri = help.match(/^\[1:23\]\(([^)]+)\)$/m)?.[1] ?? ''
 expect(parseTemporalReference(uri)).toEqual({videoID:42,sourceID:73,startMs:83450})
 const header = help.split('\n').find(line=>line.startsWith('> [!quote:tr]')) ?? ''
 expect(parseCalloutHeader(header.slice(2))).toEqual({kind:'quote:tr',uri,title:'Title'})
})

for (const layout of ['desktop','mobile'] as const) {
 test(`parcours personnalisé et SSO sur ${layout}`, async ({page},info) => {
  const mobile = layout === 'mobile'
  await page.setViewportSize(mobile ? {width:375,height:812} : {width:1280,height:840})
  await page.emulateMedia({colorScheme:mobile ? 'dark' : 'light'})
  await page.route('**/api/v1/auth/session', async route => {
   const response = await route.fetch()
   await route.fulfill({json:{...await response.json(), methods:'both'}})
  })
  const created_at = '2025-11-03T08:30:00Z'
  const keys = [
   {id:'private-id-a',name:'Assistant de veille',write_permissions:'mcp:note:create mcp:tags:add',expires_at:null,revoked_at:null},
   {id:'private-id-b',name:'Recherche locale',write_permissions:'',expires_at:'2025-12-03T08:30:00Z',revoked_at:null},
   {id:'private-id-c',name:'Ancienne intégration',write_permissions:'',expires_at:null,revoked_at:created_at},
  ].map(key=>({...key,created_at,permission:'mcp:read'}))
  await page.route('**/api/v1/api-keys',route=>route.fulfill({json:keys}))
  await page.goto('/settings/api-keys')
  await expect(page.getByText('Expirée',{exact:true})).toBeVisible()
  await expect(page.locator('main')).not.toContainText('private-id-')
  await expect(page.locator('main')).not.toContainText('mcp:')
  await page.getByRole('button',{name:'Actions pour Assistant de veille'}).click()
  await page.screenshot({path:info.outputPath('liste.png')})
  await page.keyboard.press('Escape')
  await page.getByRole('button',{name:'Nouvelle clé'}).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('radio',{name:/Lecture seule/})).toBeChecked()
  await dialog.getByLabel('Nom',{exact:true}).fill('Assistant de recherche')
  const expiry = dialog.getByLabel('Expiration',{exact:true})
  await expiry.fill('2030-07-14T18:30')
  await dialog.getByLabel('Sans expiration',{exact:true}).check()
  await expect(expiry).toBeDisabled()
  await dialog.getByLabel('Sans expiration',{exact:true}).uncheck()
  await expect(expiry).toHaveValue('2030-07-14T18:30')
  await dialog.getByRole('radio',{name:/Accès complet/}).check()
  await expect(dialog.getByText(/Cette clé pourra remplacer/)).toBeVisible()
  await dialog.getByRole('radio',{name:/Lecture seule/}).check()
  await dialog.getByRole('radio',{name:/Personnalisé/}).check()
  await dialog.getByLabel('Remplacer les notes existantes',{exact:true}).check()
  await page.screenshot({path:info.outputPath('creation.png')})
  await dialog.getByRole('button',{name:'Continuer'}).click()
  await expect(dialog.getByText('Assistant de recherche')).toBeVisible()
  await expect(dialog.getByLabel('Mot de passe',{exact:true})).toBeVisible()
  await page.screenshot({path:info.outputPath('identite-locale.png')})
  await dialog.getByLabel('Méthode de confirmation').selectOption('oidc')
  await expect(dialog.getByLabel('Mot de passe',{exact:true})).toHaveCount(0)
  await expect(dialog.getByRole('button',{name:'Confirmer avec le SSO'})).toBeVisible()
  await page.screenshot({path:info.outputPath('identite.png')})
  await dialog.getByRole('button',{name:'Retour'}).click()
  await expect(dialog.getByLabel('Remplacer les notes existantes',{exact:true})).toBeChecked()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('button',{name:'Nouvelle clé'})).toBeFocused()
  // Le secret de cette capture est une valeur de démonstration sans accès à la bibliothèque.
  await page.route('**/api/v1/api-keys', async route => {
   if (route.request().method() === 'POST') await route.fulfill({status:201,json:{secret:'exemple-de-secret-a-copier'}})
   else await route.fulfill({json:keys})
  })
  await page.getByRole('button',{name:'Nouvelle clé'}).click()
  await dialog.getByLabel('Nom',{exact:true}).fill('Lecture personnelle')
  await dialog.getByLabel('Sans expiration',{exact:true}).check()
  await dialog.getByRole('button',{name:'Créer une clé'}).click()
  await expect(dialog.locator('code')).toHaveText('exemple-de-secret-a-copier')
  await page.screenshot({path:info.outputPath('secret.png')})
  await dialog.getByRole('button',{name:'Fermer le secret'}).click()
  await expect(page.locator('code')).toHaveCount(0)
 })
}

test('confirme via SSO, annule une preuve en revenant au formulaire et émet avec la nouvelle preuve', async ({page}) => {
 await page.route('**/api/v1/auth/session', async route => {
  const response = await route.fetch()
  await route.fulfill({json:{...await response.json(), methods:'oidc'}})
 })
 await page.addInitScript(() => {window.open = () => null})
 let confirmations = 0
 await page.route('**/api/v1/api-keys/confirm', async route => {
  expect(route.request().postDataJSON().method).toBe('oidc')
  await route.fulfill({json:{confirmation:'proof-'+ ++confirmations, url:'https://example.test/authorize'}})
 })
 await page.route('**/api/v1/api-keys/cancel-confirmation', async route => {
  expect(route.request().postDataJSON()).toEqual({confirmation:'proof-1'})
  await route.fulfill({status:204})
 })
 await page.route('**/api/v1/api-keys/issue', async route => {
  expect(route.request().postDataJSON()).toEqual({confirmation:'proof-2'})
  await route.fulfill({status:201,json:{secret:'secret-de-recette'}})
 })
 await page.goto('/settings/api-keys')
 await page.getByRole('button',{name:'Nouvelle clé'}).click()
 const dialog = page.getByRole('dialog')
 await dialog.getByLabel('Nom',{exact:true}).fill('SSO')
 await dialog.getByLabel('Sans expiration',{exact:true}).check()
 await dialog.getByRole('radio',{name:/Accès complet/}).check()
 for (const attempt of [1,2]) {
  await dialog.getByRole('button',{name:'Continuer'}).click()
  await expect(dialog.getByLabel('Mot de passe',{exact:true})).toHaveCount(0)
  await dialog.getByRole('button',{name:'Confirmer avec le SSO'}).click()
  await expect(dialog.getByRole('link',{name:'Ouvrir la confirmation SSO'})).toHaveAttribute('href','https://example.test/authorize')
  if (attempt === 1) await dialog.getByRole('button',{name:'Retour'}).click()
 }
 await dialog.getByRole('button',{name:'Créer une clé'}).click()
 await expect(dialog.locator('code')).toHaveText('secret-de-recette')
 await page.keyboard.press('Escape')
 await expect(page.locator('code')).toHaveCount(0)
})
