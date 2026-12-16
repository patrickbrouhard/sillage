import { useEffect, useId, useMemo, useState } from 'react'

type Option = { id: number; label: string; detail?: string }

interface Props {
  label: string
  placeholder: string
  options: Option[]
  excluded: ReadonlySet<string>
  disabled?: boolean
  onSelect: (value: string) => void
}

// Le rapprochement local conserve la normalisation et l'ordre du catalogue affiché.
const matchText = (value: string) => value.normalize('NFC').toLocaleLowerCase('fr')

/** Recherche une option existante sans créer ni conserver une sélection distincte de l'URL. */
export function LibraryCombobox({ label, placeholder, options, excluded, disabled, onSelect }: Props) {
  const inputID = useId()
  const listID = useId()
  const [text, setText] = useState('')
  const [expanded, setExpanded] = useState(false)
  const [selected, setSelected] = useState(-1)
  // L'index de recherche n'est utile que pendant l'ouverture des suggestions.
  // Une saisie ou un déplacement au clavier réutilise le classement courant.
  const indexed = useMemo(() => {
    if (!expanded || disabled) return []
    return options.filter(option => !excluded.has(String(option.id)))
      .map(option => ({ ...option, searchLabel: matchText(option.label) }))
      .sort((a, b) => a.label.localeCompare(b.label, 'fr'))
  }, [expanded, disabled, options, excluded])
  const matches = useMemo(() => {
    const term = text.trim()
    if (!term) return indexed
    const pattern = matchText(term)
    return indexed.filter(option => option.searchLabel.includes(pattern) || option.detail?.includes(term))
  }, [indexed, text])
  const open = expanded && matches.length > 0
  const active = selected === -Infinity ? matches.length - 1 : Math.min(selected, matches.length - 1)

  useEffect(() => {
    if (open && active >= 0) {
      document.getElementById(`${listID}-${active}`)?.scrollIntoView({ block: 'nearest' })
    }
  }, [open, active, listID])

  /** Applique uniquement un choix existant ; la saisie demeure une recherche temporaire. */
  function choose(option: Option) {
    onSelect(String(option.id))
    setText('')
    setSelected(-1)
    setExpanded(false)
  }

  return <div className="library-tag-filter">
    <label htmlFor={inputID}>{label}</label>
    <input id={inputID} role="combobox" autoComplete="off" placeholder={placeholder}
      aria-autocomplete="list" aria-expanded={open} aria-controls={listID}
      aria-activedescendant={open && active >= 0 && matches[active] ? `${listID}-${active}` : undefined}
      value={text}
      onChange={event => { setText(event.target.value); setSelected(-1); setExpanded(true) }}
      onFocus={() => setExpanded(true)}
      onBlur={() => { setExpanded(false); setSelected(-1) }}
      onKeyDown={event => {
        if (event.nativeEvent.isComposing) return
        if (event.key === 'Enter') {
          event.preventDefault()
          if (open && active >= 0 && matches[active]) choose(matches[active])
        } else if (event.key === 'Escape' && open) {
          // Le premier Échap replie les suggestions ; le suivant ferme le popover natif.
          event.preventDefault()
          event.stopPropagation()
          setExpanded(false)
          setSelected(-1)
        } else if ((event.key === 'ArrowDown' || event.key === 'ArrowUp') && !disabled && options.length) {
          event.preventDefault()
          setExpanded(true)
          setSelected(event.key === 'ArrowDown'
            ? (open ? Math.min(active + 1, matches.length - 1) : 0)
            : (open && active >= 0 ? Math.max(0, active - 1) : -Infinity))
        }
      }} />
    {open && <ul id={listID} role="listbox" aria-label={label} className="tag-options">
      {matches.map((option, index) => <li key={option.id} id={`${listID}-${index}`}
        role="option" aria-selected={index === active}
        onPointerDown={event => event.preventDefault()}
        onClick={() => choose(option)}>{option.label}{option.detail && <small>{option.detail}</small>}</li>)}
    </ul>}
    {expanded && text.trim() && matches.length === 0 && <p className="muted">Aucun résultat.</p>}
  </div>
}
