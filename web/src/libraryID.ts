const maxID = '9223372036854775807'

/** Identifie les décimaux positifs du contrat REST sans les convertir en nombre JS. */
export function libraryID(value: string): string | null {
  if (!/^\d+$/.test(value)) return null
  const digits = value.replace(/^0+/, '')
  if (!digits || digits.length > maxID.length || (digits.length === maxID.length && digits > maxID)) return null
  return digits
}

/** Un nombre JSON hors de la zone sûre ne permet pas de retrouver son identité exacte. */
export function catalogID(value: number | undefined): string | null {
  return value !== undefined && Number.isSafeInteger(value) && value > 0 ? String(value) : null
}
