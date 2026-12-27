import { describe, expect, it } from 'vitest'
import { classifyColumnType } from './columnType'

describe('classifyColumnType', () => {
  it('classifies signed and unsigned DuckDB integers', () => {
    for (const type of ['TINYINT', 'SMALLINT', 'INTEGER', 'INT', 'BIGINT', 'HUGEINT', 'UTINYINT', 'USMALLINT', 'UINTEGER', 'UBIGINT', 'UHUGEINT', 'INT4', 'INT8']) {
      expect(classifyColumnType(type), type).toEqual({ label: 'INT', category: 'int' })
    }
  })

  it('classifies Arrow and DuckDB complex types', () => {
    expect(classifyColumnType('List')).toEqual({ label: 'LIST', category: 'other' })
    expect(classifyColumnType('List<Int32>')).toEqual({ label: 'LIST', category: 'other' })
    expect(classifyColumnType('FixedSizeList<Int32>')).toEqual({ label: 'LIST', category: 'other' })
    expect(classifyColumnType('STRUCT(a INTEGER, b VARCHAR)')).toEqual({ label: 'OBJ', category: 'other' })
    expect(classifyColumnType('Struct<a: Int32>')).toEqual({ label: 'OBJ', category: 'other' })
    expect(classifyColumnType('MAP(VARCHAR, INTEGER)')).toEqual({ label: 'MAP', category: 'other' })
    expect(classifyColumnType('Map<Utf8, Int32>')).toEqual({ label: 'MAP', category: 'other' })
  })

  it('does not misclassify INTERVAL as INT', () => {
    expect(classifyColumnType('INTERVAL')).toEqual({ label: 'IVTL', category: 'date' })
  })
})
