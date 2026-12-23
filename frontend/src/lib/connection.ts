/** The connected database and schema a card's SQL runs against. No value: the canvas's own tables ("Canvas" in the menu). */
export interface Connection { catalog: string; schema: string }

export const connectionLabel = (c: Connection) => `${c.catalog} · ${c.schema}`
export const connectionKey = (c?: Connection) => (c ? `${c.catalog}\n${c.schema}` : '')
