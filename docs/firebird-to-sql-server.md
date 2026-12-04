---
title: Migrate Firebird to SQL Server without a Firebird server
description: "Migrate a Firebird database to Microsoft SQL Server: export the .fdb to CSV without a Firebird server, map the types, load with BULK INSERT."
lang: en
---

# Migrate Firebird to SQL Server

The data part of a Firebird to Microsoft SQL Server migration: get every table of a Firebird 2.5–5.0 database into SQL Server. [fbrescue](https://github.com/formeo/fbrescue), a free, open-source (MIT) tool, reads the `.fdb` file directly, so the old Firebird server does not have to run and no ODBC driver is needed.

## 1. Export

```
fbrescue export old.fdb --out data
```

You get `data/schema.sql` with the table definitions and one CSV per table: comma-separated, UTF-8, a header row, NULL as an empty field and an empty string as `""`. If the database uses `CHARACTER SET NONE` for text written by a Windows program, add `--charset WIN1251` (or the code page it used).

## 2. Create the tables

`schema.sql` is Firebird SQL. Create the same tables in SQL Server with these types:

| Firebird (`schema.sql`) | SQL Server |
|---|---|
| `SMALLINT`, `INTEGER`, `BIGINT`, `DATE`, `TIME` | the same |
| `TIMESTAMP` | `datetime2` |
| `NUMERIC(p,s)`, `DECIMAL(p,s)` | `decimal(p,s)` |
| `INT128` | `decimal(38,0)` — values of more than 38 digits do not fit |
| `DECFLOAT` | `decimal(38,s)` if the values fit, otherwise `float` (about 15 significant digits) |
| `FLOAT` / `DOUBLE PRECISION` | `real` / `float` |
| `BOOLEAN` | `bit` — the CSV has `true` / `false`: load into `varchar(5)`, then `CAST(col AS bit)` |
| `CHAR(n)` / `VARCHAR(n)` | `nchar(n)` / `nvarchar(n)` |
| `BLOB SUB_TYPE TEXT` | `nvarchar(max)` |
| `BLOB SUB_TYPE BINARY` (or `0`) | `varbinary(max)` — the CSV has hex: load into `varchar(max)`, then `CONVERT(varbinary(max), col, 2)` |
| `TIMESTAMP WITH TIME ZONE` | `datetimeoffset` — the CSV shows the local time and the zone name: load into `nvarchar`, then convert |

Names in `schema.sql` are quoted upper case (`"CUSTOMERS"`). SQL Server reads double-quoted names when `QUOTED_IDENTIFIER` is on (the default in SSMS; `sqlcmd` needs `-I`), or write them in brackets: `[CUSTOMERS]`. `NUMERIC` precision in `schema.sql` is the maximum for the storage size (`NUMERIC(18,2)` for a `NUMERIC(12,2)` column); use the original precision if you know it.

## 3. Load

`BULK INSERT` reads the file on the SQL Server machine: copy the `data` folder there, or to a share the server can read.

```
BULK INSERT [CUSTOMERS] FROM 'C:\data\CUSTOMERS.csv'
WITH (FORMAT = 'CSV', FIRSTROW = 2, CODEPAGE = '65001', KEEPNULLS);
```

Every table at once, from PowerShell:

```
Get-ChildItem C:\data\*.csv | ForEach-Object {
  sqlcmd -S . -d target -Q "BULK INSERT [$($_.BaseName)] FROM '$($_.FullName)' WITH (FORMAT = 'CSV', FIRSTROW = 2, CODEPAGE = '65001', KEEPNULLS)"
}
```

`FORMAT = 'CSV'` needs SQL Server 2017 or later; on older versions use the Import Flat File wizard in SSMS. `KEEPNULLS` keeps empty fields NULL instead of giving them the column's default. Check how empty strings arrive on a table where they matter.

## 4. What to recreate

fbrescue moves tables and rows. Primary and foreign keys, indexes, generators, triggers, procedures and views are not exported: create them in SQL Server, and rewrite PSQL procedures and triggers in T-SQL. If a key column becomes `IDENTITY`, add `KEEPIDENTITY` to `BULK INSERT` so the old keys stay, then run `DBCC CHECKIDENT ('CUSTOMERS', RESEED);`. For a `SEQUENCE`, restart it past the largest key: `ALTER SEQUENCE customers_seq RESTART WITH 10001;`.

## 5. Check the result

`fbrescue export` prints the number of rows of every table (`--json` gives them in machine-readable form). Compare them with `SELECT COUNT(*) FROM [CUSTOMERS];` in SQL Server. Exit status 2 means some rows were left out: the reasons are in the summary and in `_errors.jsonl`.

More about the CSV files: [Export a Firebird database to CSV]({{ '/firebird-to-csv/' | relative_url }}). The same steps for PostgreSQL: [Migrate Firebird to PostgreSQL]({{ '/firebird-to-postgresql/' | relative_url }}).
