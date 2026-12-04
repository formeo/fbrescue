---
title: Migrar Firebird para SQL Server sem servidor Firebird
description: "Migre um banco Firebird para o Microsoft SQL Server: exporte o .fdb para CSV sem servidor Firebird, mapeie os tipos, carregue com BULK INSERT."
lang: pt-BR
---

# Migrar Firebird para SQL Server

A parte dos dados de uma migração do Firebird para o Microsoft SQL Server: levar todas as tabelas de um banco Firebird 2.5–5.0 para o SQL Server. O [fbrescue](https://github.com/formeo/fbrescue), uma ferramenta gratuita e de código aberto (licença MIT), lê o arquivo `.fdb` diretamente, então o servidor Firebird antigo não precisa estar rodando e nenhum driver ODBC é necessário.

## 1. Exportar

```
fbrescue export antigo.fdb --out dados
```

Você recebe `dados/schema.sql` com as definições das tabelas e um CSV por tabela: separado por vírgulas, UTF-8, com linha de cabeçalho, NULL como campo vazio e string vazia como `""`. Se o programa gravava texto em `CHARACTER SET NONE`, acrescente `--charset WIN1252` (ou a página de código que ele usava).

## 2. Criar as tabelas

O `schema.sql` está em SQL do Firebird. Crie as mesmas tabelas no SQL Server com estes tipos:

| Firebird (`schema.sql`) | SQL Server |
|---|---|
| `SMALLINT`, `INTEGER`, `BIGINT`, `DATE`, `TIME` | os mesmos |
| `TIMESTAMP` | `datetime2` |
| `NUMERIC(p,s)`, `DECIMAL(p,s)` | `decimal(p,s)` |
| `INT128` | `decimal(38,0)` — valores com mais de 38 dígitos não cabem |
| `DECFLOAT` | `decimal(38,s)` se os valores couberem, senão `float` (cerca de 15 dígitos significativos) |
| `FLOAT` / `DOUBLE PRECISION` | `real` / `float` |
| `BOOLEAN` | `bit` — o CSV tem `true` / `false`: carregue em `varchar(5)` e depois `CAST(col AS bit)` |
| `CHAR(n)` / `VARCHAR(n)` | `nchar(n)` / `nvarchar(n)` |
| `BLOB SUB_TYPE TEXT` | `nvarchar(max)` |
| `BLOB SUB_TYPE BINARY` (ou `0`) | `varbinary(max)` — o CSV tem hexadecimal: carregue em `varchar(max)` e depois `CONVERT(varbinary(max), col, 2)` |
| `TIMESTAMP WITH TIME ZONE` | `datetimeoffset` — o CSV mostra a hora local e o nome do fuso: carregue em `nvarchar` e depois converta |

Os nomes no `schema.sql` estão em maiúsculas entre aspas (`"CLIENTES"`). O SQL Server lê nomes entre aspas duplas quando `QUOTED_IDENTIFIER` está ativo (o padrão no SSMS; o `sqlcmd` precisa de `-I`), ou escreva-os entre colchetes: `[CLIENTES]`. A precisão de `NUMERIC` no `schema.sql` é a máxima para o tamanho de armazenamento (`NUMERIC(18,2)` para uma coluna `NUMERIC(12,2)`); use a precisão original se você a conhecer.

## 3. Carregar

O `BULK INSERT` lê o arquivo na máquina do SQL Server: copie a pasta `dados` para lá, ou para um compartilhamento que o servidor consiga ler.

```
BULK INSERT [CLIENTES] FROM 'C:\dados\CLIENTES.csv'
WITH (FORMAT = 'CSV', FIRSTROW = 2, CODEPAGE = '65001', KEEPNULLS);
```

Todas as tabelas de uma vez, no PowerShell:

```
Get-ChildItem C:\dados\*.csv | ForEach-Object {
  sqlcmd -S . -d destino -Q "BULK INSERT [$($_.BaseName)] FROM '$($_.FullName)' WITH (FORMAT = 'CSV', FIRSTROW = 2, CODEPAGE = '65001', KEEPNULLS)"
}
```

`FORMAT = 'CSV'` exige SQL Server 2017 ou posterior; em versões mais antigas use o assistente Import Flat File do SSMS. `KEEPNULLS` mantém os campos vazios como NULL em vez de aplicar o valor padrão da coluna. Confira como as strings vazias chegaram numa tabela em que elas importam.

## 4. O que recriar

O fbrescue leva tabelas e linhas. Chaves primárias e estrangeiras, índices, generators, triggers, procedures e views não são exportados: crie-os no SQL Server e reescreva procedures e triggers de PSQL em T-SQL. Se uma coluna de chave virar `IDENTITY`, acrescente `KEEPIDENTITY` ao `BULK INSERT` para manter as chaves antigas e depois rode `DBCC CHECKIDENT ('CLIENTES', RESEED);`. Para uma `SEQUENCE`, reinicie-a depois da maior chave: `ALTER SEQUENCE clientes_seq RESTART WITH 10001;`.

## 5. Conferir o resultado

O `fbrescue export` mostra o número de linhas de cada tabela (`--json` dá os números em formato legível por máquina). Compare com `SELECT COUNT(*) FROM [CLIENTES];` no SQL Server. Código de saída 2 significa que algumas linhas ficaram de fora: os motivos estão no resumo e em `_errors.jsonl`.

Mais sobre os arquivos CSV: [Exportar um banco Firebird para CSV]({{ '/pt/firebird-to-csv/' | relative_url }}). Os mesmos passos para o PostgreSQL: [Migrar Firebird para PostgreSQL]({{ '/pt/firebird-to-postgresql/' | relative_url }}).
