---
title: "Recuperação de banco Firebird: diagnóstico e extração de dados"
description: "Recuperação remota de bancos Firebird 2.5–5.0 danificados pelo autor do fbrescue: diagnóstico de uma cópia, extração dos dados e relatório das perdas."
lang: pt-BR
---

# Serviço de recuperação de bancos Firebird

Quando o `gfix` e o `gbak` não passam do dano, eu posso fazer a recuperação. Sou Roman, autor do [fbrescue](https://github.com/formeo/fbrescue), uma ferramenta gratuita e de código aberto (MIT) que lê arquivos Firebird 2.5–5.0 danificados sem o servidor. Trabalho remotamente, só com uma cópia do arquivo, e informo por escrito o que foi recuperado e o que foi perdido. Atendimento por escrito, em inglês ou russo.

## Primeiro me escreva, sem o banco

Envie para [{{ site.contact_email }}](mailto:{{ site.contact_email }}):

- o texto exato do erro, copiado, não redigitado;
- a versão do Firebird e o tamanho do arquivo;
- o que aconteceu antes da falha (queda de energia, disco cheio, cópia durante o uso);
- se existe um backup antigo ou o script que criou o banco.

Não anexe o banco. Combinamos como transferir uma cópia, ou o acesso remoto à sua máquina, depois da primeira análise. Respondo em até um dia útil.

## Como o trabalho acontece

1. **Análise do texto do erro, gratuita.** 15–20 minutos. Você fica sabendo se vale a pena pagar pelo caso e o que não fazer com o arquivo enquanto isso.
2. **Diagnóstico de uma cópia, pago.** As ferramentas do próprio Firebird em cópias separadas, depois `fbrescue info` e `scan`. Você recebe a lista de tabelas, o que está danificado e um orçamento da próxima etapa.
3. **Extração dos dados.** CSV, SQL ou JSON Lines, ou um banco novo preenchido com `fbrescue load`. Junto vai um relatório: linhas por tabela, o que não pôde ser lido e por quê.
4. **A sua conferência.** Você confere saldos, totais e documentos no seu sistema. Eu apago as minhas cópias de trabalho na data combinada.

## Preços

| Serviço | O que você recebe | Preço |
|---|---|--:|
| Diagnóstico | O que está danificado, por tabela; previsão e orçamento | a partir de US$ 75 |
| Extração de dados | Todas as linhas legíveis em CSV, SQL ou JSON Lines; a lista de perdas | a partir de US$ 300 |
| Banco novo | Tabelas e dados carregados em um banco Firebird novo, contagem de linhas conferida | a partir de US$ 700 |
| Esquema completo | Índices, restrições, generators, triggers, procedures a partir do seu DDL | orçamento à parte |

O valor do diagnóstico é descontado da extração se você seguir em frente. Cada etapa é paga antecipadamente, por invoice.

## Exemplo de relatório

Um banco de teste sintético, não de um cliente: o banco `shop` do conjunto de testes do fbrescue, Firebird 5.0, três tabelas, 21 230 linhas. Um bloco de 64 KB no meio do arquivo foi zerado, como deixa uma área ruim do disco ou uma cópia interrompida. [tools/sample/sample.sh](https://github.com/formeo/fbrescue/blob/main/tools/sample/sample.sh) o recria.

**As ferramentas do Firebird.** O `gfix -v -full` informa 8 erros em páginas de dados e 17 erros em páginas do banco; ele só informa. O `gbak -b -g` para no meio do backup:

```
gbak: ERROR:database file appears corrupt
gbak: ERROR:    page 776 is of wrong type (expected data, found purposely undefined)
gbak:Exiting before completion due to errors
```

**A exportação do fbrescue**, comparada com a exportação do banco intacto:

| Tabela | Linhas antes | Exportadas | Mesmos valores | Observações |
|---|--:|--:|--:|---|
| CUSTOMERS | 2 000 | 2 000 | 2 000 | |
| ORDERS | 5 000 | 4 688 | 4 650 | 312 pedidos (ID 3797–4108) estavam nas 8 páginas zeradas e se perderam; 38 têm NOTE vazio, o texto estava em uma página zerada |
| ITEMS | 14 230 | 14 230 | 14 230 | 888 itens pertencem aos pedidos perdidos |

20 918 de 21 230 linhas exportadas (98,5%), nenhuma alterada sem aviso. Os 46 problemas estão listados em `_errors.jsonl` com a página e o motivo. O SHA-256 do arquivo danificado é o mesmo antes e depois.

**O que o dono teria de decidir**: redigitar os 312 pedidos a partir do papel ou de outro sistema, ou carregar os 888 itens sem os pedidos; recriar os índices e as restrições no banco novo.

## O que eu não prometo

- **Todos os dados.** Linhas em páginas zeradas ou sobrescritas se perderam; quanto volta se sabe depois do diagnóstico, não antes.
- **Um sistema funcionando logo após a exportação.** O fbrescue recupera tabelas e linhas; índices, triggers, procedures e usuários são trabalho à parte.
- **Firebird 1.5 ou InterBase.** Só depois de uma verificação à parte.
- **Atendimento de emergência.** Respondo em até um dia útil e trabalho à noite, UTC+5.

## Os seus dados

- Trabalho só com uma cópia e registro o SHA-256 do que recebi.
- Para dados sensíveis posso trabalhar por acesso remoto à sua máquina, e o arquivo não sai dela.
- NDA sob pedido.
- As cópias de trabalho são apagadas 14 dias após o fim do trabalho, salvo outro acordo; confirmo a exclusão por escrito.
- Os seus dados nunca aparecem em exemplos ou publicações.

## Tente primeiro por conta própria

O fbrescue é gratuito: os [passos de recuperação]({{ '/pt/' | relative_url }}) e as [páginas de erros]({{ '/pt/errors/' | relative_url }}) muitas vezes bastam. Se não bastarem, [me escreva](mailto:{{ site.contact_email }}).
