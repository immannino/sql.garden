/**
 * Where a card's SQL runs. No value: the canvas's own tables ("Canvas" in the
 * menu). With a schema: DuckDB, looking there first. With an empty schema: the
 * Postgres server itself, in Postgres SQL.
 */
export interface Connection { catalog: string; schema: string }

export const connectionLabel = (c: Connection) => (c.schema ? `${c.catalog} · ${c.schema}` : `${c.catalog} (Postgres)`)
export const connectionKey = (c?: Connection) => (c ? `${c.catalog}\n${c.schema}` : '')
