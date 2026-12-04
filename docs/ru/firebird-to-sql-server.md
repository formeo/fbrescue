---
title: Миграция Firebird в SQL Server без сервера Firebird
description: "Перенос базы Firebird в Microsoft SQL Server: выгрузка .fdb в CSV без сервера Firebird, соответствие типов, загрузка через BULK INSERT."
lang: ru
---

# Миграция Firebird в SQL Server

Эта страница — про перенос данных при миграции с Firebird на Microsoft SQL Server: как перенести все таблицы базы Firebird 2.5–5.0. [fbrescue](https://github.com/formeo/fbrescue), бесплатная утилита с открытым кодом (лицензия MIT), читает файл `.fdb` напрямую, поэтому старый сервер Firebird запускать не нужно, и ODBC-драйвер тоже не нужен.

## 1. Выгрузка

```
fbrescue export old.fdb --out data
```

Получится `data/schema.sql` с описаниями таблиц и по CSV на таблицу: поля через запятую, UTF-8, строка заголовков, NULL — пустое поле, пустая строка — `""`. Если программа под Windows хранила текст в `CHARACTER SET NONE`, добавьте `--charset WIN1251` (или кодовую страницу, с которой она работала).

## 2. Создать таблицы

`schema.sql` написан на SQL Firebird. Создайте в SQL Server те же таблицы с такими типами:

| Firebird (`schema.sql`) | SQL Server |
|---|---|
| `SMALLINT`, `INTEGER`, `BIGINT`, `DATE`, `TIME` | те же |
| `TIMESTAMP` | `datetime2` |
| `NUMERIC(p,s)`, `DECIMAL(p,s)` | `decimal(p,s)` |
| `INT128` | `decimal(38,0)` — значения длиннее 38 цифр не поместятся |
| `DECFLOAT` | `decimal(38,s)`, если значения помещаются, иначе `float` (около 15 значащих цифр) |
| `FLOAT` / `DOUBLE PRECISION` | `real` / `float` |
| `BOOLEAN` | `bit` — в CSV `true` / `false`: загрузите в `varchar(5)`, затем `CAST(col AS bit)` |
| `CHAR(n)` / `VARCHAR(n)` | `nchar(n)` / `nvarchar(n)` |
| `BLOB SUB_TYPE TEXT` | `nvarchar(max)` |
| `BLOB SUB_TYPE BINARY` (или `0`) | `varbinary(max)` — в CSV шестнадцатеричный вид: загрузите в `varchar(max)`, затем `CONVERT(varbinary(max), col, 2)` |
| `TIMESTAMP WITH TIME ZONE` | `datetimeoffset` — в CSV местное время и имя пояса: загрузите в `nvarchar`, затем преобразуйте |

Имена в `schema.sql` записаны прописными буквами в кавычках (`"CUSTOMERS"`). SQL Server понимает имена в двойных кавычках, когда включён `QUOTED_IDENTIFIER` (в SSMS по умолчанию; `sqlcmd` нужен ключ `-I`), или пишите их в квадратных скобках: `[CUSTOMERS]`. Точность `NUMERIC` в `schema.sql` максимальная для размера хранения: `NUMERIC(18,2)` вместо `NUMERIC(12,2)`. Если знаете исходную точность, используйте её.

## 3. Загрузка

`BULK INSERT` читает файл на машине с SQL Server: скопируйте папку `data` туда или в сетевую папку, доступную серверу.

```
BULK INSERT [CUSTOMERS] FROM 'C:\data\CUSTOMERS.csv'
WITH (FORMAT = 'CSV', FIRSTROW = 2, CODEPAGE = '65001', KEEPNULLS);
```

Все таблицы сразу, из PowerShell:

```
Get-ChildItem C:\data\*.csv | ForEach-Object {
  sqlcmd -S . -d target -Q "BULK INSERT [$($_.BaseName)] FROM '$($_.FullName)' WITH (FORMAT = 'CSV', FIRSTROW = 2, CODEPAGE = '65001', KEEPNULLS)"
}
```

`FORMAT = 'CSV'` есть в SQL Server 2017 и новее; в старых версиях используйте мастер Import Flat File в SSMS. `KEEPNULLS` оставляет пустые поля NULL, а не подставляет значение колонки по умолчанию. Проверьте, как загрузились пустые строки, на таблице, где они важны.

## 4. Что создать заново

fbrescue переносит таблицы и строки. Первичные и внешние ключи, индексы, генераторы, триггеры, процедуры и представления не выгружаются: создайте их в SQL Server, а процедуры и триггеры на PSQL перепишите на T-SQL. Если ключевая колонка становится `IDENTITY`, добавьте в `BULK INSERT` параметр `KEEPIDENTITY`, чтобы старые ключи сохранились, а затем выполните `DBCC CHECKIDENT ('CUSTOMERS', RESEED);`. Для `SEQUENCE` перезапустите её за максимальным ключом: `ALTER SEQUENCE customers_seq RESTART WITH 10001;`.

## 5. Проверить результат

`fbrescue export` печатает число строк каждой таблицы (`--json` выдаёт их в машиночитаемом виде). Сравните их с `SELECT COUNT(*) FROM [CUSTOMERS];` в SQL Server. Код выхода 2 значит, что часть строк не выгружена: причины — в итоговой сводке и в `_errors.jsonl`.

Подробнее о CSV — [выгрузка базы Firebird в CSV]({{ '/ru/firebird-to-csv/' | relative_url }}). Те же шаги для PostgreSQL — [миграция Firebird в PostgreSQL]({{ '/ru/firebird-to-postgresql/' | relative_url }}).
