import { describe, expect, it } from 'vitest'
import { isReadOnly } from './sqlText'

describe('isReadOnly', () => {
  it('accepts reads', () => {
    for (const sql of ['SELECT 1', '  -- note\nselect * from t', 'FROM t LIMIT 5', 'WITH a AS (SELECT 1) SELECT * FROM a;',
      "SELECT 'drop table x' AS s", 'SELECT "update" FROM t', '(SELECT 1) UNION (SELECT 2)']) {
      expect(isReadOnly(sql), sql).toBe(true)
    }
  })

  it('refuses writes, however they start', () => {
    for (const sql of ['INSERT INTO t VALUES (1)', 'UPDATE t SET a = 1', 'DROP TABLE t', 'SELECT 1; DELETE FROM t',
      'WITH a AS (SELECT 1) INSERT INTO t SELECT * FROM a', "COPY t TO 'x.csv'", "SELECT nextval('s') FROM t; SET x = 1", '']) {
      expect(isReadOnly(sql), sql).toBe(false)
    }
  })
})
