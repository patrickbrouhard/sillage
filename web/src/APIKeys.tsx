import { useEffect, useRef, useState } from 'react'
import { Icon, IconButton } from './IconButton'
import { apiFetch, authSnapshot, authEpoch, isAuthenticated, subscribeAuth } from './auth'

interface Key { id: string; name: string; permission: string; write_permissions?: string; created_at: string; expires_at: string | null; revoked_at: string | null }

const grants = [
 ['mcp:video:add', 'Importer des vidéos'], ['mcp:transcript:ensure', 'Acquérir les transcriptions'],
 ['mcp:tags:add', 'Ajouter des tags'], ['mcp:note:create', 'Créer des notes'],
 ['mcp:note:replace', 'Remplacer les notes existantes'],
] as const

const presets = [
 {name: 'Accès complet', description: 'Toutes les opérations MCP disponibles.'},
 {name: 'Enrichissement', description: 'Ajouter du contenu en préservant les notes existantes.'},
 {name: 'Lecture seule', description: 'Rechercher et consulter le contenu.'},
 {name: 'Personnalisé', description: 'Choisir les opérations autorisées.'},
] as const
type Preset = typeof presets[number]['name']
type Step = 'draft' | 'identity' | 'secret' | 'detail'

/** Déduit le niveau des droits effectifs, y compris pour les clés déjà émises. */
function level(rights: string[]): Preset {
 if (!rights.length) return 'Lecture seule'
 if (grants.every(([id]) => rights.includes(id))) return 'Accès complet'
 if (rights.length === 4 && grants.slice(0, 4).every(([id]) => rights.includes(id))) return 'Enrichissement'
 return 'Personnalisé'
}

const dateFormat = new Intl.DateTimeFormat('fr-FR', {dateStyle: 'medium', timeStyle: 'short'})

function displayDate(value: string | null) {
 return value ? dateFormat.format(new Date(value)) : 'Sans expiration'
}

/** Présente les droits effectifs sans dépendre de la sélection du formulaire. */
function PermissionList({rights}: {rights: string[]}) {
 return <ul className="key-permissions">
  <li>Rechercher et consulter le contenu</li>
  {grants.filter(([id]) => rights.includes(id)).map(([id, label]) => <li key={id}>{label}</li>)}
 </ul>
}

/** Gère les accès MCP ; le secret éphémère ne rejoint aucun stockage navigateur. */
export function APIKeys() {
 const [keys, setKeys] = useState<Key[]>([])
 const [name, setName] = useState('')
 const [expiration, setExpiration] = useState('')
 const [never, setNever] = useState(false)
 const [secret, setSecret] = useState('')
 const [permissions, setPermissions] = useState<string[]>([])
 const [method, setMethod] = useState<'local'|'oidc'>('local')
 const [password, setPassword] = useState('')
 const [confirmation, setConfirmation] = useState('')
 const [providerURL, setProviderURL] = useState('')
 const policy = authSnapshot().methods
 const selectedMethod = policy === 'both' ? method : policy
 const [error, setError] = useState('')
 const [busy, setBusy] = useState(false)
 const pending = useRef(false)
 const alive = useRef(true)
 const generation = useRef(0)
 const [step, setStep] = useState<Step | null>(null)
 const [preset, setPreset] = useState<Preset>('Lecture seule')
 const [detail, setDetail] = useState<Key | null>(null)
 const [menu, setMenu] = useState<string | null>(null)
 const modal = useRef<HTMLDialogElement>(null)
 const heading = useRef<HTMLHeadingElement>(null)
 const openButton = useRef<HTMLButtonElement>(null)
 const menuTrigger = useRef<HTMLButtonElement | null>(null)
 const [loaded, setLoaded] = useState(false)
 useEffect(() => {
  const dialog = modal.current
  if (step && !dialog?.open) dialog?.showModal()
  if (!step && dialog?.open) dialog.close()
  if (step) heading.current?.focus()
 }, [step])
 useEffect(() => {
  if (!menu) return
  const dismiss = (event: PointerEvent | FocusEvent) => {
   if (event.target instanceof Node && !menuTrigger.current?.parentElement?.contains(event.target)) setMenu(null)
  }
  const escape = (event: KeyboardEvent) => {
   if (event.key === 'Escape') { setMenu(null); menuTrigger.current?.focus() }
  }
  document.addEventListener('pointerdown', dismiss)
  document.addEventListener('focusin', dismiss)
  document.addEventListener('keydown', escape)
  return () => {
   document.removeEventListener('pointerdown', dismiss)
   document.removeEventListener('focusin', dismiss)
   document.removeEventListener('keydown', escape)
  }
 }, [menu])
 function selectPreset(value: Preset) {
  setPreset(value)
  if (value !== 'Personnalisé') setPermissions(grants.slice(0, value === 'Accès complet' ? 5 : value === 'Enrichissement' ? 4 : 0).map(([id]) => id))
 }
 function openDraft() {
  setName(''); setExpiration(''); setNever(false); selectPreset('Lecture seule')
  setError(''); setMenu(null); setMethod('local'); setStep('draft')
 }
 async function leave(next: 'draft' | null) {
  if (step !== 'secret' && (pending.current || busy)) return
  if (confirmation && !await cancelConfirmation()) return
  setSecret(''); setPassword(''); setError(''); setStep(next)
 }
 // Réévaluer le statut à la prochaine échéance même si la page reste ouverte.
 const [now, setNow] = useState(Date.now)
 useEffect(() => {
  let nextExpiry = Infinity
  for (const key of keys) {
   if (key.revoked_at || !key.expires_at) continue
   const expiry = Date.parse(key.expires_at)
   if (expiry > now) nextExpiry = Math.min(nextExpiry, expiry)
  }
  if (!Number.isFinite(nextExpiry)) return
  const delay = Math.min(nextExpiry - Date.now(), 2_147_483_647)
  const timer = window.setTimeout(() => setNow(Date.now()), delay)
  return () => window.clearTimeout(timer)
 }, [keys, now])
 async function refresh() {
  const epoch = authEpoch()
  const response = await apiFetch('/api/v1/api-keys', { cache: 'no-store' })
  if (!response.ok) throw new Error('Liste indisponible.')
  const data = await response.json()
  if (alive.current && isAuthenticated() && epoch === authEpoch()) { setKeys(data); setNow(Date.now()); setLoaded(true) }
 }
 useEffect(() => {
  alive.current = true
  void refresh().catch(() => setError('Impossible de charger les clés.'))
  let previous = authSnapshot()
  let previousEpoch = authEpoch()
  const unsubscribe = subscribeAuth(() => {
   const next = authSnapshot()
   const nextEpoch = authEpoch()
   // Le CSRF est stable pour un cookie donné : il détecte aussi un remplacement
   // de session depuis un autre onglet, sans exposer le cookie HttpOnly.
   if (next.status !== 'authenticated' || next.csrf !== previous.csrf || nextEpoch !== previousEpoch) {
    generation.current++
    setStep(null); setMenu(null); setDetail(null); setError('')
    setConfirmation(''); setPassword(''); setProviderURL('')
    setSecret('')
   }
   previous = next
   previousEpoch = nextEpoch
  })
  return () => { alive.current = false; generation.current++; unsubscribe() }
 }, [])
 async function cancelConfirmation() {
  setBusy(true)
  try {
   const result = await apiFetch('/api/v1/api-keys/cancel-confirmation', {
    method: 'POST',
    headers: {'Content-Type': 'application/json'},
    body: JSON.stringify({confirmation}),
   })
   if (!result.ok) throw new Error()
   setConfirmation('')
   setProviderURL('')
   return true
  } catch {
   setError('Annulation non confirmée. Réessayez.')
   return false
  } finally {
   setBusy(false)
  }
 }
 async function mutate(action: 'create' | 'revoke' | 'all', id?: string) {
  if (pending.current) return
  if (action !== 'create' && !window.confirm(action === 'all' ? 'Révoquer toutes les clés API ? Les sessions Web resteront ouvertes.' : 'Révoquer cette clé API ?')) return
  pending.current = true; setBusy(true); setError(''); setSecret('')
  const epoch = authEpoch(); const current = generation.current
  try {
   const draft = action === 'create' ? {name, expires_at: never ? null : new Date(expiration).toISOString()} : undefined
   let proof = confirmation
   if (action === 'create' && permissions.length && !confirmation) {
    const popup = selectedMethod === 'oidc' ? window.open('about:blank', '_blank') : null
    if (popup) popup.opener = null
    try {
     const response = await apiFetch('/api/v1/api-keys/confirm', {
      method:'POST', headers:{'Content-Type':'application/json'},
      body:JSON.stringify({...draft, permissions, method:selectedMethod, password:selectedMethod==='local'?password:undefined}),
     })
     if (!response.ok) throw new Error('Confirmation refusée.')
     const data = await response.json()
     if (!alive.current || epoch !== authEpoch() || current !== generation.current) {popup?.close();return}
     setConfirmation(data.confirmation); setPassword('')
     if(data.url){setProviderURL(data.url);popup?.location.replace(data.url);return}
     proof = data.confirmation
    } catch {popup?.close();setError('Confirmation impossible. Vérifiez la méthode et vos identifiants.'); return}
   }
   const path = action === 'create' ? (proof ? '/issue' : '') : action === 'all' ? '/revoke-all' : '/' + id
   const response = await apiFetch('/api/v1/api-keys' + path, {
    method: action === 'revoke' ? 'DELETE' : 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: action === 'create' ? JSON.stringify(proof ? {confirmation:proof} : draft) : undefined,
   })
   if (!response.ok) throw new Error('Opération non confirmée.')
   if (action === 'create') {
    const data = await response.json()
    // Une reconnexion ou un verrouillage invalide aussi une réponse HTTP réussie.
    if (alive.current && isAuthenticated() && epoch === authEpoch() && current === generation.current) { setSecret(data.secret); setStep('secret'); setConfirmation(''); setProviderURL('') }
   }
   await refresh()
  } catch {
   if (alive.current) setError('Résultat non confirmé. Actualisez la liste avant de réessayer. Si une clé a été créée sans que vous receviez son secret, révoquez-la puis créez-en une nouvelle.')
  } finally { pending.current = false; if (alive.current) setBusy(false) }
 }
 const replacement = permissions.includes('mcp:note:replace')
 const title = step === 'identity' ? 'Confirmer votre identité' : step === 'secret' ? 'Clé créée' : step === 'detail' ? 'Permissions de la clé' : 'Nouvelle clé'
 return <section className="tag-catalog api-keys-page">
  <title>Clés API · Sillage</title>
  <header className="key-header">
   <h1>Clés API</h1>
   <button ref={openButton} className="button key-primary" onClick={openDraft}><Icon name="plus"/> Nouvelle clé</button>
  </header>
  <div className="key-toolbar">
   <span>{loaded ? `${keys.length} clé${keys.length > 1 ? 's' : ''}` : 'Chargement des clés…'}</span>
   <IconButton icon="refresh" label="Actualiser" disabled={busy} onClick={() => void refresh().then(() => setError('')).catch(() => setError('Liste indisponible.'))}/>
  </div>
  {!step && error && <p role="alert">{error}</p>}
  {loaded && !keys.length && <p className="state-panel">Aucune clé API.</p>}
  <ul className="key-list">{keys.map(key => {
   const rights = key.write_permissions?.split(/\s+/).filter(Boolean) ?? []
   const status = key.revoked_at ? 'Révoquée' : key.expires_at && Date.parse(key.expires_at) <= now ? 'Expirée' : 'Active'
   return <li key={key.id} className="key-row">
    <div className="key-name"><strong>{key.name}</strong><span>{level(rights)}</span></div>
    <span className="key-status" data-active={status === 'Active'}>{status}</span>
    <div className="key-date"><span>Création</span>{displayDate(key.created_at)}</div>
    <div className="key-date"><span>Expiration</span>{displayDate(key.expires_at)}</div>
    <div className="key-actions">
     <button type="button" className="button key-more" aria-label={`Actions pour ${key.name}`} aria-expanded={menu === key.id}
      onClick={event => {menuTrigger.current = event.currentTarget; setMenu(menu === key.id ? null : key.id)}}>•••</button>
     {menu === key.id && <div className="key-dropdown">
      <button onClick={() => {setDetail(key);setMenu(null);setError('');setStep('detail')}}>Voir les permissions</button>
      <button className="key-danger" disabled={busy || Boolean(key.revoked_at)} onClick={() => {setMenu(null); menuTrigger.current?.focus(); void mutate('revoke',key.id)}}>Révoquer</button>
     </div>}
    </div>
   </li>
  })}</ul>
  <footer className="key-footer"><button className="button key-danger" disabled={busy || !keys.some(key => !key.revoked_at)} onClick={() => void mutate('all')}>Révoquer toutes les clés</button></footer>
  <dialog ref={modal} className="tag-delete-dialog key-dialog" aria-labelledby="key-dialog-title"
   onCancel={event => {event.preventDefault(); void leave(null)}}
   onClose={() => {(detail ? menuTrigger.current : openButton.current)?.focus(); setDetail(null)}}>
   <header className="key-header"><h2 ref={heading} tabIndex={-1} id="key-dialog-title">{title}</h2>
    <IconButton icon="clear" label="Fermer" disabled={busy} onClick={() => void leave(null)}/>
   </header>
   {step === 'draft' && <form onSubmit={event => {event.preventDefault(); if (permissions.length) {setError('');setStep('identity')} else void mutate('create')}}>
    <div className="key-draft-scroll"><fieldset disabled={busy} className="key-fields">
     <label>Nom<input required maxLength={128} value={name} onChange={event => setName(event.target.value)}/></label>
     <label>Expiration<input type="datetime-local" required={!never} disabled={never} value={expiration} onChange={event => setExpiration(event.target.value)}/></label>
     <label className="key-check"><input type="checkbox" checked={never} onChange={event => setNever(event.target.checked)}/> Sans expiration</label>
     <fieldset className="key-profiles"><legend>Permissions</legend>
      {presets.map(option => <label key={option.name} className="key-profile" data-selected={preset === option.name}>
       <input type="radio" name="key-preset" checked={preset === option.name} onChange={() => selectPreset(option.name)}/>
       <span><strong>{option.name}</strong><small>{option.description}</small></span>
      </label>)}
     </fieldset>
     {preset === 'Personnalisé' && <fieldset className="key-custom"><legend>Opérations autorisées</legend>
      <small>La lecture est incluse dans toutes les clés.</small>
      {grants.map(([id,label]) => <label key={id} className="key-check"><input type="checkbox" checked={permissions.includes(id)} onChange={event => setPermissions(event.target.checked ? [...permissions,id] : permissions.filter(p => p !== id))}/>{label}</label>)}
     </fieldset>}
    </fieldset></div>
     {replacement && <p className="key-warning">Cette clé pourra remplacer le contenu de vos notes existantes.</p>}
    <div className="key-buttons"><button type="button" className="button" disabled={busy} onClick={() => void leave(null)}>Annuler</button>
     <button className="button key-primary" disabled={busy}>{permissions.length ? 'Continuer' : 'Créer une clé'}</button></div>
   </form>}
   {step === 'identity' && <form onSubmit={event => {event.preventDefault(); void mutate('create')}}>
    <div className="key-summary"><strong>{name}</strong><span>{level(permissions)} · {never ? 'Sans expiration' : 'Expire le '+displayDate(expiration)}</span>
     <PermissionList rights={permissions}/>
    </div>
    {replacement && <p className="key-warning">Cette clé pourra remplacer le contenu de vos notes existantes.</p>}
    {!confirmation && <fieldset disabled={busy} className="key-fields">
     {policy === 'both' && <label>Méthode de confirmation<select value={method} onChange={event => {setMethod(event.target.value === 'local' ? 'local' : 'oidc');setPassword('')}}><option value="local">Mot de passe local</option><option value="oidc">SSO</option></select></label>}
     {selectedMethod === 'local' ? <label>Mot de passe<input required type="password" autoComplete="current-password" value={password} onChange={event => setPassword(event.target.value)}/></label> : <p>Confirmez votre identité auprès du fournisseur SSO.</p>}
    </fieldset>}
    {providerURL && <p>Terminez la confirmation SSO puis revenez ici. <a href={providerURL} target="_blank" rel="noopener noreferrer">Ouvrir la confirmation SSO</a></p>}
    <div className="key-buttons"><button type="button" className="button" disabled={busy} onClick={() => void leave('draft')}>Retour</button>
     <button className="button key-primary" disabled={busy}>{confirmation ? 'Créer une clé' : selectedMethod === 'local' ? 'Confirmer et créer' : 'Confirmer avec le SSO'}</button></div>
   </form>}
   {step === 'secret' && <><p>Copiez le secret de <strong>{name}</strong> avant de fermer cette fenêtre. Il ne sera plus consultable.</p>
    <code className="key-secret">{secret}</code><div className="key-buttons">
     <button className="button" onClick={async () => {try {await navigator.clipboard.writeText(secret)} catch {setError('Copie impossible. Sélectionnez le secret pour le copier manuellement.')}}}>Copier</button>
     <button className="button key-primary" onClick={() => void leave(null)}>Fermer le secret</button></div></>}
   {step === 'detail' && detail && <><strong>{detail.name}</strong><PermissionList rights={detail.write_permissions?.split(/\s+/) ?? []}/></>}
   {step && error && <p role="alert">{error}</p>}
  </dialog>
 </section>
}
