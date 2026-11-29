import type { application } from '../../wailsjs/go/models'

export function queriesMentioningTable(queries: application.SavedQuery[], engine: string, table: string) {
  const name = table.toLowerCase()
  const quoted = engine === 'postgresql' ? name.replaceAll('"', '""') : name.replaceAll('`', '``')
  return queries.filter(query => {
    const sql = query.sql.toLowerCase()
    return sql.includes(name) || sql.includes(quoted)
  })
}
