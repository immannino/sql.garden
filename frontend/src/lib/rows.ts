/** A row count; with a plus when reading stopped and there are more. */
export const rowCountLabel = (n: number, more?: boolean) => `${n.toLocaleString()}${more ? '+' : ''}`
