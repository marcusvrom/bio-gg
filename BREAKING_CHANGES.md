# Breaking Changes

Mudanças que quebram compatibilidade com versões anteriores.

> **Convenção de versão:** seguimos [Semantic Versioning](https://semver.org/lang/pt-BR/).
> Uma breaking change obrigatoriamente incrementa o **MAJOR** (ex.: `1.x.x → 2.0.0`),
> exceto enquanto estamos em `0.x.x` (pré-release), onde o **MINOR** pode conter breaks.

---

## [Unreleased]

Nenhuma breaking change planejada para o próximo release.

---

## v0.1.0 — 2026-02-26

Release inicial. Não há versão anterior, portanto não há breaking changes.

### Contratos estabelecidos nesta versão

Os itens abaixo são os contratos que futuras versões devem respeitar ou
documentar explicitamente neste arquivo caso sejam alterados.

#### Schema DynamoDB (Single Table `bio-gg`)

| PK | SK | Tipo |
|---|---|---|
| `USER#<username>` | `PROFILE#<username>` | UserProfile |
| `USER#<username>` | `LINK#<provider>` | UserLink |
| `USER#<username>` | `LINK#riot` | RiotIntegration |
| `USER#<username>` | `COMMENT#<RFC3339>#<id>` | Comment |

Qualquer alteração no formato de PK ou SK é uma breaking change de schema
e requer migração de dados.

#### Variáveis de ambiente obrigatórias em produção

- `ENV` — deve ser `"production"` para desativar credenciais estáticas
- `AWS_REGION` — região AWS da tabela DynamoDB
- `DYNAMO_TABLE` — nome da tabela
- `DISCORD_CLIENT_ID` / `DISCORD_CLIENT_SECRET` — credenciais OAuth2
- `SESSION_SECRET` — deve ser trocado do valor padrão

#### Endpoint público

| Método | Path | Contrato |
|---|---|---|
| `GET` | `/health` | Retorna `{"status":"ok"\|"degraded","dynamodb":"ok"\|"unreachable","time":"<RFC3339>"}` |

---

## Guia para registrar uma breaking change

Ao introduzir uma mudança incompatível, adicione uma entrada neste arquivo
**no mesmo commit** seguindo o template abaixo:

```markdown
## vX.Y.Z — AAAA-MM-DD

### [COMPONENTE AFETADO] Descrição curta da mudança

**Antes:**
\```go
// como era
\```

**Depois:**
\```go
// como ficou
\```

**Motivo:** por que a mudança foi necessária.

**Como migrar:** passo a passo para quem está atualizando.
```
