# Changelog

Todas as mudanças notáveis neste projeto são documentadas aqui.

Formato baseado em [Keep a Changelog](https://keepachangelog.com/pt-BR/1.0.0/).
Versionamento segue [Semantic Versioning](https://semver.org/lang/pt-BR/).

---

## [Unreleased]

> Funcionalidades em desenvolvimento ativo, ainda não em uma release.

### Planejado
- Discord OAuth2 — autenticação via `/auth/discord` e `/auth/discord/callback`
- CRUD de perfil — criação de `@username`, bio e links sociais
- Integração Riot Games — vinculação de conta e busca de Elo/KDA do Valorant
- Worker Pool — fetch assíncrono da Riot API com goroutines e channels
- Rate Limiting Token Bucket — proteção do sistema de comentários contra spam
- Sistema de comentários — com autenticação e rate limiting por usuário

---

## [0.1.0] - 2026-02-26

### Adicionado
- **Módulo Go** — `github.com/marcusvrom/bio-gg` inicializado com Go 1.24
- **Servidor HTTP** (`cmd/api/main.go`) — chi v5 com middleware de logging,
  recovery, request ID e real IP; graceful shutdown com timeout de 15s
- **`GET /health`** — endpoint que pinga o DynamoDB e retorna status JSON
  (`ok` ou `degraded`) com timestamp UTC
- **`internal/config`** — carregamento de configuração via variáveis de
  ambiente com defaults para desenvolvimento local
- **`internal/models`** — entidades do domínio com Single Table Design
  documentado: `UserProfile`, `UserLink`, `RiotIntegration`, `Comment`
- **`internal/repository`** — `DynamoClient` que abstrai aws-sdk-go-v2;
  usa `BaseEndpoint` para DynamoDB Local e IAM role em produção
- **`cmd/migrate`** — criação idempotente da tabela DynamoDB com billing
  `PAY_PER_REQUEST`
- **`docker-compose.yml`** — DynamoDB Local (`:8000`) + Admin UI (`:8001`)
  com volume persistente
- **`Makefile`** — targets: `run`, `build`, `migrate`, `docker-up`,
  `docker-down`, `docker-logs`, `test`, `tidy`, `dev`
- **`.env.example`** — documentação de todas as variáveis de ambiente
- **`.gitignore`** — ignora `bin/`, `vendor/`, `.env`, IDEs

### Dependências adicionadas
- `github.com/go-chi/chi/v5 v5.2.5`
- `github.com/aws/aws-sdk-go-v2 v1.41.2`
- `github.com/aws/aws-sdk-go-v2/config v1.32.10`
- `github.com/aws/aws-sdk-go-v2/credentials v1.19.10`
- `github.com/aws/aws-sdk-go-v2/service/dynamodb v1.56.0`

---

[Unreleased]: https://github.com/marcusvrom/bio-gg/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/marcusvrom/bio-gg/releases/tag/v0.1.0
