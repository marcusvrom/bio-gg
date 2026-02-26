# Bio.gg

Plataforma estilo link-in-bio focada 100% no público gamer, com atualização de dados de contas em tempo real.

## Stack Tecnológica

| Camada | Tecnologia |
|---|---|
| Backend | Go 1.24 (standard library + chi v5) |
| Banco de dados | AWS DynamoDB (Single Table Design) |
| Infra local | Docker Compose |
| Auth | OAuth2 via Discord |
| Integração | Riot Games API (Valorant) |

## Pré-requisitos

- [Go 1.24+](https://golang.org/dl/)
- [Docker](https://docs.docker.com/get-docker/) + Docker Compose
- [AWS CLI](https://aws.amazon.com/cli/) (opcional, para inspeção local)

## Setup do ambiente

### 1. Clone e configure as variáveis de ambiente

```bash
git clone https://github.com/marcusvrom/bio-gg.git
cd bio-gg
cp .env.example .env
# Edite .env com suas credenciais do Discord e Riot
```

### 2. Suba a infraestrutura local

```bash
make docker-up
```

Isso inicia dois containers:
- **DynamoDB Local** em `http://localhost:8000`
- **DynamoDB Admin UI** (interface visual) em `http://localhost:8001`

### 3. Crie a tabela

```bash
make migrate
```

O comando é idempotente — seguro executar múltiplas vezes.

### 4. Inicie o servidor

```bash
make run
```

Ou tudo de uma vez com `make dev`.

### Verificar que está funcionando

```bash
curl http://localhost:8080/health
# {"status":"ok","dynamodb":"ok","time":"..."}
```

## Comandos disponíveis

| Comando | Descrição |
|---|---|
| `make dev` | Sobe infra + migra tabela + inicia servidor |
| `make run` | Inicia o servidor API |
| `make build` | Compila para `bin/api` |
| `make migrate` | Cria/verifica a tabela DynamoDB (idempotente) |
| `make docker-up` | Sobe DynamoDB Local + Admin UI |
| `make docker-down` | Derruba os containers |
| `make docker-logs` | Acompanha os logs dos containers |
| `make test` | Executa todos os testes com `-race` |
| `make tidy` | Executa `go mod tidy` |

## Estrutura do projeto

```
bio-gg/
├── cmd/
│   ├── api/main.go          # Entrypoint do servidor HTTP
│   └── migrate/main.go      # Cria a tabela DynamoDB
├── internal/                # Código privado da aplicação
│   ├── config/              # Configuração via env vars
│   ├── handlers/            # Handlers HTTP
│   ├── models/              # Entidades do domínio
│   ├── repository/          # Comunicação com DynamoDB (isolada aqui)
│   └── services/            # Regras de negócio
├── pkg/                     # Código reutilizável/exportável
│   ├── discordclient/       # Cliente OAuth2 Discord
│   └── riotclient/          # Cliente API Riot Games
├── docker-compose.yml
├── Makefile
└── .env.example
```

> **Por que `internal/`?** O Go impõe que pacotes dentro de `internal/` só podem ser importados por código dentro do mesmo módulo. Isso garante que `repository`, `services` e `handlers` não vazem para fora da aplicação — encapsulamento no nível do toolchain.

## Modelagem do Banco (Single Table Design)

Toda a aplicação usa **uma única tabela DynamoDB** chamada `bio-gg`. A estratégia permite buscar todos os dados de um perfil com **uma única `Query`**, sem JOINs.

### Schema de chaves

| PK | SK | Entidade |
|---|---|---|
| `USER#alice` | `PROFILE#alice` | Perfil do usuário |
| `USER#alice` | `LINK#twitter` | Link social (Twitter) |
| `USER#alice` | `LINK#twitch` | Link social (Twitch) |
| `USER#alice` | `LINK#riot` | Integração Riot Games |
| `USER#alice` | `COMMENT#<RFC3339>#<id>` | Comentário (ordenável por data) |

### Por que o timestamp no SK do comentário?

```
COMMENT#2026-02-26T14:00:00Z#01JTXYZ...
```

O DynamoDB ordena os itens pelo SK lexicograficamente. Usando RFC3339 como prefixo, todos os comentários de um usuário ficam automaticamente ordenados do mais antigo ao mais novo sem nenhum índice adicional.

## Variáveis de ambiente

Veja o arquivo [`.env.example`](.env.example) com todas as variáveis disponíveis e seus valores padrão para desenvolvimento local.

## Arquitetura de concorrência (roadmap)

- **Worker Pool** com goroutines e channels para fetch assíncrono na Riot API (não bloqueia o carregamento do perfil)
- **Rate Limiting Token Bucket** no sistema de comentários para prevenir spam

## Documentação adicional

- [CHANGELOG.md](CHANGELOG.md) — histórico de versões
- [BREAKING_CHANGES.md](BREAKING_CHANGES.md) — mudanças incompatíveis com versões anteriores
