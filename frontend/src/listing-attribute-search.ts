type Row = Record<string, any>

export function isBrandDictionaryAttribute(def: Row): boolean {
  return /brand|бренд|品牌/i.test(String(def?.name || ''))
}

const noBrandNames = new Set(['нет бренда', 'без бренда', 'no brand', '无品牌', '没有品牌'])
function normalized(value: unknown): string {
  return String(value ?? '').trim().normalize('NFKC').toLocaleLowerCase()
}

export function rankDictionaryValues(rows: Row[], query = '', preferNoBrand = false): Row[] {
  const unique = new Map<string, { row: Row; index: number }>()
  rows.forEach((row, index) => {
    const id = row?.id
    const value = String(row?.value ?? '').trim()
    if (id == null || !value) return
    const key = String(id)
    const current = unique.get(key)
    if (!current || (!current.row.value && value)) unique.set(key, { row: { ...row, value }, index: current?.index ?? index })
  })
  const needle = normalized(query)
  const score = ({ row, index }: { row: Row; index: number }) => {
    const label = normalized(row.value)
    if (preferNoBrand && noBrandNames.has(label)) return -2
    if (needle && label === needle) return -1
    if (needle && label.startsWith(needle)) return 0
    if (needle && label.includes(needle)) return 1
    return index + 2
  }
  return [...unique.values()].sort((a, b) => score(a) - score(b)).map(item => item.row)
}
