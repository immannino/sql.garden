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

  it('classifies Arrow primitive types from DuckDB WASM', () => {
    for (const t of ['Int', 'Int8', 'Int16', 'Int32', 'Int64', 'Uint', 'Uint8', 'Uint32', 'Uint64']) {
      expect(classifyColumnType(t), t).toEqual({ label: 'INT', category: 'int' })
    }
    for (const t of ['Float16', 'Float32', 'Float64']) {
      expect(classifyColumnType(t), t).toEqual({ label: 'FLOAT', category: 'float' })
    }
    expect(classifyColumnType('Decimal128(10, 2)')).toEqual({ label: 'DEC', category: 'float' })
    expect(classifyColumnType('Bool')).toEqual({ label: 'BOOL', category: 'bool' })
    expect(classifyColumnType('Timestamp[us]')).toEqual({ label: 'TS', category: 'date' })
    expect(classifyColumnType('Utf8')).toEqual({ label: 'TEXT', category: 'text' })
    expect(classifyColumnType('LargeUtf8')).toEqual({ label: 'TEXT', category: 'text' })
    expect(classifyColumnType('Date32')).toEqual({ label: 'DATE', category: 'date' })
    expect(classifyColumnType('Time64')).toEqual({ label: 'TIME', category: 'date' })
  })
})
