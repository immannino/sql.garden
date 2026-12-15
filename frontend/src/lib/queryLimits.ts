/**
 * Most rows a node's result keeps in memory (query results, chart data).
 * Queries still run in full and report the true total; rows past this are
 * counted but never sent to the UI. Exports re-run the query unlimited.
 */
export const RESULT_ROW_LIMIT = 50_000
