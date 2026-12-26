/** Postgres functions suggested in SQL that runs on the server. */
export const POSTGRES_FUNCTIONS = [
  // Aggregates
  'count', 'sum', 'avg', 'min', 'max', 'array_agg', 'string_agg', 'json_agg', 'jsonb_agg',
  'json_object_agg', 'jsonb_object_agg', 'bool_and', 'bool_or', 'every',
  'percentile_cont', 'percentile_disc', 'mode', 'stddev', 'stddev_pop', 'stddev_samp', 'variance', 'corr',
  // Window
  'row_number', 'rank', 'dense_rank', 'percent_rank', 'cume_dist', 'ntile', 'lag', 'lead',
  'first_value', 'last_value', 'nth_value',
  // Conditional and types
  'coalesce', 'nullif', 'greatest', 'least', 'cast', 'to_char', 'to_date', 'to_number', 'to_timestamp',
  // Date and time
  'now', 'current_date', 'current_timestamp', 'clock_timestamp', 'date_trunc', 'date_part', 'extract',
  'age', 'make_date', 'make_interval', 'make_timestamptz', 'generate_series', 'date_bin',
  // Strings
  'concat', 'concat_ws', 'format', 'length', 'lower', 'upper', 'initcap', 'trim', 'ltrim', 'rtrim',
  'btrim', 'left', 'right', 'lpad', 'rpad', 'repeat', 'replace', 'reverse', 'substring', 'substr',
  'position', 'strpos', 'split_part', 'starts_with', 'regexp_replace', 'regexp_match', 'regexp_matches',
  'regexp_split_to_array', 'regexp_split_to_table', 'string_to_array', 'string_to_table', 'md5', 'encode', 'decode',
  // Numbers
  'abs', 'ceil', 'floor', 'round', 'trunc', 'mod', 'power', 'sqrt', 'ln', 'log', 'exp', 'sign',
  'random', 'width_bucket',
  // JSON
  'to_json', 'to_jsonb', 'row_to_json', 'json_build_object', 'jsonb_build_object', 'json_build_array',
  'jsonb_build_array', 'jsonb_set', 'jsonb_insert', 'jsonb_pretty', 'jsonb_typeof', 'jsonb_array_length',
  'jsonb_array_elements', 'jsonb_array_elements_text', 'jsonb_each', 'jsonb_each_text',
  'jsonb_object_keys', 'jsonb_path_query', 'jsonb_to_recordset',
  // Arrays
  'unnest', 'array_length', 'array_append', 'array_cat', 'array_position', 'array_remove', 'array_to_string', 'cardinality',
  // Database
  'pg_size_pretty', 'pg_total_relation_size', 'pg_relation_size', 'pg_database_size', 'pg_typeof',
  'current_user', 'current_database', 'current_schema', 'gen_random_uuid',
]
