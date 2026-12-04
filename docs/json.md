# JSON output schema

`info --json`, `scan --json`, `tables --json`, `page --json`,
`export --json` and `load --json` write one JSON object to standard output.
`report` always writes one JSON object, with or without `--json`.

Schema version 1 applies to these seven documents. Every document has a top-level
integer field:

```json
"schema_version": 1
```

The version does not apply to the table rows written by `export --format
jsonl`: their fields are the database's column names. `_errors.jsonl` is a
separate diagnostic data file documented in the README.

## Compatibility promise

Within a major fbrescue version, schema version 1 keeps the field names,
meanings and JSON types described below:

- an existing field is not removed, renamed or changed to another JSON type;
- a required field is not made optional, and an optional field is not made
  required;
- new optional fields may be added without changing `schema_version`;
- consumers must ignore fields they do not know;
- object field order, indentation and the trailing newline are not part of the
  contract.

A breaking change requires a new major fbrescue version and an incremented
`schema_version`. Tests in `cmd/fbrescue/json_schema_test.go` pin the complete
field sets, including optional fields, and check the version emitted by every
command.

In the tables below, **always** means the field is present for that object;
**optional** means it is omitted when empty or not applicable. An always-present
`header` can still be `null` when the database header is damaged. Integers are
JSON numbers; consumers that need exact transaction numbers above 2^53 should
use an arbitrary-precision JSON number parser.

## `info --json`

| Field | Type | Presence | Meaning |
|---|---|---|---|
| `schema_version` | integer | always | `1` |
| `files` | array of file objects | always | Main and secondary database files |
| `page_size` | integer | always | Page size in bytes |
| `pages` | integer | always | Number of logical pages |
| `header` | header object or `null` | always | Header fields; `null` if unreadable |
| `warnings` | array of strings | always | Open/header warnings |

File object:

| Field | Type | Presence | Meaning |
|---|---|---|---|
| `path` | string | always | Path used to open the file |
| `first_page` | integer | always | First logical page in this file |
| `pages` | integer | always | Pages stored in this file |

Header object:

| Field | Type | Presence | Meaning |
|---|---|---|---|
| `ods` | string | always | ODS major and minor version |
| `firebird` | string | optional | Firebird version inferred from ODS |
| `dialect` | integer | always | SQL dialect |
| `attributes` | array of strings | always | Recognized header attributes |
| `unknown_flags` | integer | optional | Unrecognized header flag bits |
| `created` | string | always | Creation time, `YYYY-MM-DD HH:MM:SS` |
| `created_utc` | boolean | always | Whether `created` is UTC rather than server local time |
| `oldest_transaction` | integer | always | Oldest interesting transaction |
| `oldest_active` | integer | always | Oldest active transaction |
| `oldest_snapshot` | integer | always | Oldest snapshot transaction |
| `next_transaction` | integer | always | Last started transaction |
| `next_attachment` | integer | always | Next attachment ID |

## `scan --json`

| Field | Type | Presence | Meaning |
|---|---|---|---|
| `schema_version` | integer | always | `1` |
| `warnings` | array of strings | always | Open/header warnings |
| `pages` | integer | always | Total logical pages |
| `used_pages` | integer | always | Pages marked in use |
| `free_pages` | integer | always | Pages marked free |
| `page_types` | object of integers | always | Used-page counts keyed by page type name |
| `transactions` | transactions object | optional | Transaction counts; omitted if unknown |
| `relations` | array of relation objects | always | Per-table page and record counts |
| `problems` | array of problem objects | always | Structural inconsistencies found |

Transactions object: `next`, `committed`, `active`, `dead` and `limbo` are
always-present integers. `next` is the last started transaction; `active`
includes transactions whose process died.

Relation object:

| Field | Type | Presence | Meaning |
|---|---|---|---|
| `id` | integer | always | Relation ID |
| `first_pointer_page` | integer | always | First pointer page, or `0` if unknown |
| `pointer_pages` | integer | always | Reachable pointer pages |
| `data_pages` | integer | always | Reachable data pages |
| `records` | integer | always | Primary record versions, including deleted |
| `deleted` | integer | always | Primary versions marked deleted |
| `versions` | integer | always | Back versions |

Problem object: `page` (integer), `kind` (string) and `message` (string) are
always present. `kind` values are `read-error`, `missing-pip`, `invalid-type`,
`wrong-page-number`, `bad-slots`, `pointer-chain`, `pointer-target`,
`orphan-data-page` and `tip-chain`.

## `tables --json`

| Field | Type | Presence | Meaning |
|---|---|---|---|
| `schema_version` | integer | always | `1` |
| `tables` | array of table objects | always | User tables in catalog order |
| `warnings` | array of strings | always | Database and catalog warnings |

Table object: `id` (integer), `name` (string), `formats` (integer, number of
record formats) and `columns` (array of column objects) are always present.

Column object:

| Field | Type | Presence | Meaning |
|---|---|---|---|
| `name` | string | always | Column name |
| `type` | string | always | SQL type, including array bounds |
| `not_null` | boolean | always | Whether the column is NOT NULL |
| `exported` | boolean | always | Whether export writes this column |
| `note` | string | optional | Why the column is not exported |

## `export --json`

This is the export summary on standard output, not the exported table files.

| Field | Type | Presence | Meaning |
|---|---|---|---|
| `schema_version` | integer | always | `1` |
| `tables` | array of export table objects | always | One object per selected table |
| `warnings` | array of strings | always | Data omitted or possibly wrong |
| `notes` | array of strings | always | Informational messages; no data lost |
| `errors` | integer | always | Number of lines in `_errors.jsonl` |

Export table object:

| Field | Type | Presence | Meaning |
|---|---|---|---|
| `name` | string | always | Table name |
| `file` | string | always | Main output file name |
| `rows` | integer | always | Rows written to the main file |
| `skipped` | integer | always | Existing rows that could not be exported |
| `warned` | boolean | always | Some values may be wrong; see warnings |
| `omitted_columns` | array of strings | optional | Columns not written |
| `deleted` | integer | optional | Deleted rows written with `--include-deleted` |
| `deleted_file` | string | optional | Deleted-row output file |
| `versions` | integer | optional | Versions written with `--versions all` |
| `versions_file` | string | optional | Version output file |

## `load --json`

| Field | Type | Presence | Meaning |
|---|---|---|---|
| `schema_version` | integer | always | `1` |
| `committed` | boolean | always | Whether the row transaction was confirmed committed |
| `tables` | array of load table objects | always | One object per selected table reached by recovery |
| `warnings` | array of strings | always | Data omitted or possibly wrong; any warning prevents commit |
| `notes` | array of strings | always | Informational messages; no data lost |
| `errors` | integer | always | Number of recovery diagnostics |
| `diagnostics` | array of diagnostic objects | always | Recovery errors that would otherwise be written to `_errors.jsonl` |

Load table object:

| Field | Type | Presence | Meaning |
|---|---|---|---|
| `name` | string | always | Table name |
| `rows` | integer | always | Recovered rows sent to the target before a commit or rollback |
| `skipped` | integer | always | Existing rows that could not be recovered |
| `omitted_columns` | array of strings | optional | Columns not recovered |

Diagnostic object:

| Field | Type | Presence | Meaning |
|---|---|---|---|
| `table` | string | always | Table name |
| `page` | integer | optional | Data page number |
| `line` | integer | optional | Record slot number |
| `column` | string | optional | Column whose value could not be recovered |
| `reason` | string | always | Diagnostic message |

`committed: true` is emitted only after every selected row has been inserted and
the row transaction has committed. On ordinary failure the rows are rolled back
and the newly created empty tables are dropped. After an uncertain commit,
`committed` remains `false`, but that does not prove that no rows reached the
target: the schema is deliberately left in place and the target must be
inspected before retrying. Operational errors such as an invalid target or a
failed insert are printed on standard error; the JSON document contains the
recovery result when one is available.

## `page --json`

| Field | Type | Presence | Meaning |
|---|---|---|---|
| `schema_version` | integer | always | `1` |
| `page` | integer | always | Requested logical page number |
| `type` | integer | always | Raw page type byte |
| `type_name` | string | always | Decoded page type |
| `flags` | integer | always | Raw page flags byte |
| `stored_page_number` | integer | optional | Number stored on an ODS 12+ page |
| `fields` | object | optional | Page-type-specific fields |
| `records` | array of record objects | optional | Records on a data page |
| `pages` | array of integers | optional | Data-page slots on a pointer page |
| `problems` | array of strings | always | Page decoding problems |

`fields` is an object with these possible keys:

| Key | Type | Page type |
|---|---|---|
| `relation` | integer | pointer, data |
| `table` | string | pointer, data; empty if the name is unknown |
| `sequence` | integer | pointer, data, blob |
| `next` | integer | pointer, transaction inventory |
| `states` | object of integers | transaction inventory; counts by `active`, `limbo`, `dead`, `committed` |
| `lead_page` | integer | blob |
| `length` | integer | blob |

Record object:

| Field | Type | Presence | Meaning |
|---|---|---|---|
| `line` | integer | always | Record slot number |
| `offset` | integer | always | Byte offset on the page |
| `length` | integer | always | Stored record length |
| `transaction` | integer | always | Full transaction number, including 48-bit values |
| `transaction_state` | string | optional | `active`, `limbo`, `dead` or `committed` |
| `flags` | array of strings | always | Decoded record flags |
| `back_version` | string | optional | Older version location, `page:line` |
| `format` | integer | always | Record format number |
| `values` | object of strings | optional | Display strings keyed by column name |
| `values_error` | string | optional | Why values are absent or uncertain |

`values` is diagnostic display text, not recovered data: strings are quoted and
long values are truncated. Use `export` for complete typed values.

## `report`

| Field | Type | Presence | Meaning |
|---|---|---|---|
| `schema_version` | integer | always | `1` |
| `tool` | string | always | `fbrescue ` followed by the tool version |
| `file` | report file object | always | File counts and sizes, without paths |
| `header` | report header object or `null` | always | Non-sensitive header fields |
| `warnings` | array of strings | always | Anonymized open/header warnings |
| `scan` | scan object | always | The scan fields above, without `schema_version` or scan warnings |
| `catalog` | report catalog object | always | Catalog error and anonymized warnings |
| `export` | report export object | optional | Dry-run export summary |
| `tables` | array of report table objects | always | Anonymized table summaries |

Report file object: `size` (integer, bytes), `files` (integer), `page_size`
(integer) and `pages` (integer) are always present.

Report header object: `ods` (string), `dialect` (integer), `attributes` (array
of strings), `oldest_transaction`, `oldest_active`, `oldest_snapshot` and
`next_transaction` (integers) are always present.

Report catalog object: `error` (string, optional) and `warnings` (array of
strings, always).

Report export object:

| Field | Type | Presence | Meaning |
|---|---|---|---|
| `rows` | integer | always | Rows written by the dry-run export |
| `skipped` | integer | always | Rows that could not be exported |
| `errors` | integer | always | Diagnostic error count |
| `reasons` | object of integers | always | Error counts keyed by anonymized reason |
| `warnings` | array of strings | always | Anonymized export warnings |
| `notes` | array of strings | always | Anonymized export notes |

Report table object: `name` (string, `T<relation ID>`), `formats` (integer),
`columns` (array of SQL type strings), `rows` (integer), `skipped` (integer)
and `deleted_on_disk` (integer) are always present.

### Report anonymization contract

The report is intended to be safe to attach to a bug report:

- exported row values, column values, BLOB contents and record display values
  are never included;
- database paths and file names are not included; known file names in
  diagnostics are replaced by `db`;
- a table name is replaced by `T<relation ID>` both in diagnostics and in
  `tables[].name`;
- each distinct column name is replaced by `C<n>`, numbered in first-seen
  catalog order; `tables[].columns` contains SQL types, not column names;
- known table and column names in errors, warnings and notes are replaced as
  whole identifiers, longest name first;
- in `export.reasons` keys, every run of decimal digits is additionally
  replaced by `N` before reasons are aggregated.

`TestReportHasNoData` checks every corpus database and damaged shop copies for
file names, table names, column names and exported text values. The scan's
relation IDs, page numbers, counts, SQL types and header attributes remain in
the report deliberately.
