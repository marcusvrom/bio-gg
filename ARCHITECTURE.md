# Arquitetura e Decisões Técnicas

Este documento explica **por que** cada arquivo e pacote existe, qual problema ele resolve,
e quais conceitos do Go estão sendo aplicados. O objetivo é servir como guia de estudo
junto com o código — leia este arquivo com o código aberto ao lado.

---

## Índice

1. [Estrutura de módulo Go](#1-estrutura-de-módulo-go)
2. [cmd/ — Entrypoints da aplicação](#2-cmd--entrypoints-da-aplicação)
3. [internal/ — Código privado](#3-internal--código-privado)
4. [pkg/ — Código exportável](#4-pkg--código-exportável)
5. [docker-compose.yml](#5-docker-composeyml)
6. [Makefile](#6-makefile)
7. [Decisões de dependências](#7-decisões-de-dependências)
8. [Histórico de decisões](#8-histórico-de-decisões)

> **Versão deste documento:** v0.2.0 (2026-02-26) — adicionados
> `internal/session`, `internal/handlers/auth`, `internal/handlers/profile`,
> `internal/repository/profile`, `pkg/riotclient/client`,
> `pkg/riotclient/workerpool`.

---

## 1. Estrutura de módulo Go

### `go.mod`

**O que é:** declara o nome do módulo e a versão mínima do Go.

**Por que o caminho é `github.com/marcusvrom/bio-gg`:**
Em Go, o nome do módulo é um identificador único — não uma URL de rede. O toolchain
usa esse identificador para resolver imports internos no disco local. O prefixo
`github.com/` é apenas uma convenção para evitar colisão de nomes globalmente.
Quando você escreve:

```go
import "github.com/marcusvrom/bio-gg/internal/config"
```

O Go lê o `go.mod`, encontra `module github.com/marcusvrom/bio-gg`, e resolve o
import para `./internal/config` no seu disco. Nenhuma requisição de rede acontece.
A rede só seria usada se outra pessoa fizesse `go get github.com/marcusvrom/bio-gg`.

**Por que não imports relativos (`../config`):**
Go proíbe imports relativos entre pacotes diferentes por design. Isso evita que a
localização física dos arquivos no disco quebre imports quando o projeto é movido ou
reorganizado. O módulo é sempre a âncora.

---

## 2. `cmd/` — Entrypoints da aplicação

A convenção `cmd/<nome>/main.go` é o padrão da comunidade Go para projetos com mais
de um executável. Cada subpasta dentro de `cmd/` compila em um binário separado.

### `cmd/api/main.go`

**O que faz:** inicializa todas as dependências e sobe o servidor HTTP.

**Por que as dependências são inicializadas aqui:**
Em Go não há um container de injeção de dependência "mágico". Dependências são
construídas explicitamente no `main` e passadas para quem precisa delas (Dependency
Injection manual). Isso torna o fluxo completamente legível — você consegue seguir
cada dependência do ponto de criação até o ponto de uso sem nenhuma indireção.

**Graceful Shutdown — por que é importante:**
Sem graceful shutdown, matar o processo com `Ctrl+C` ou `SIGTERM` (como o Kubernetes
faz) aborta requisições em andamento abruptamente. O padrão implementado:

```go
quit := make(chan os.Signal, 1)
signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
<-quit  // bloqueia aqui até receber o sinal

ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
srv.Shutdown(ctx)  // espera as requisições ativas terminarem (até 15s)
```

O servidor para de aceitar novas conexões imediatamente, mas aguarda as conexões
ativas finalizarem. Após 15 segundos força o encerramento.

**Por que `go func()` para o `ListenAndServe`:**
`ListenAndServe` bloqueia a goroutine que o chama. Para conseguir escutar o sinal
de shutdown na goroutine principal, o servidor precisa rodar em uma goroutine
separada. Esse é um padrão de concorrência Go muito comum: usar `go func()` para
trabalho bloqueante, e o `main` cuida do ciclo de vida.

**`ReadTimeout` / `WriteTimeout` / `IdleTimeout`:**
Sem esses limites, um cliente malicioso pode manter conexões abertas indefinidamente,
esgotando as goroutines disponíveis (Slowloris attack). Esses valores são a primeira
linha de defesa contra esse tipo de abuso.

---

### `cmd/migrate/main.go`

**O que faz:** cria a tabela DynamoDB com o schema correto.

**Por que é um binário separado e não uma função no `main` da API:**
Separar a migração do servidor segue o princípio de responsabilidade única. O servidor
não deve criar infraestrutura ao subir — isso causaria race condition em deploys com
múltiplas instâncias. A migração roda uma vez, manualmente ou em um job de CI/CD,
antes do deploy.

**Por que a criação de tabela é idempotente:**

```go
var alreadyExists *types.ResourceInUseException
if errors.As(err, &alreadyExists) {
    return nil  // já existe, tudo certo
}
```

`errors.As` é a forma correta em Go de verificar o tipo de um erro dentro de uma
cadeia de wrapping. Não usamos `err.Error() == "..."` (frágil) nem type assertion
direta `err.(*types.ResourceInUseException)` (não funciona com erros encapsulados).

---

## 3. `internal/` — Código privado

**Por que `internal/` e não só colocar tudo em pacotes normais:**
O Go impõe em nível de compilador que pacotes dentro de `internal/` só podem ser
importados por código dentro do mesmo módulo. Se alguém tentar importar
`github.com/marcusvrom/bio-gg/internal/config` de fora do módulo, o build falha com
erro claro. Isso é encapsulamento garantido pelo toolchain, não por convenção.

---

### `internal/config/config.go`

**O que faz:** lê variáveis de ambiente e entrega uma `struct Config` tipada.

**Por que uma struct em vez de ler `os.Getenv` espalhado pelo código:**
Se você lê `os.Getenv("PORT")` em dez lugares diferentes, e um dia o nome da variável
mudar, você tem dez lugares para atualizar — e o compilador não vai te avisar porque
é uma string. Com a struct, a configuração tem um único ponto de entrada e o
compilador garante que `cfg.Port` sempre existe e é uma `string`.

**Por que `getEnv(key, default)`:**
Essa função de conveniência evita o padrão verboso que apareceria em todo lugar:

```go
// Sem a helper — repetitivo e propenso a erro
v := os.Getenv("PORT")
if v == "" {
    v = "8080"
}
```

**Por que `ENV=local` muda o comportamento do DynamoDB client:**
Em produção, o código roda numa instância EC2 ou container ECS com uma IAM Role
atachada. O SDK descobre as credenciais automaticamente via metadata endpoint.
Em local, não há IAM Role, e o SDK tentaria chamar `http://169.254.169.254` (IP do
metadata EC2) e travaria por timeout. A flag `ENV=local` injeta credenciais estáticas
falsas (`"local"/"local"`) para o SDK satisfazer a exigência de credenciais sem fazer
nenhuma chamada de rede.

---

### `internal/models/models.go`

**O que faz:** define as structs que representam os itens da tabela DynamoDB.

**Por que as structs têm tags `dynamodbav`:**

```go
Username string `dynamodbav:"username"`
```

O pacote `attributevalue` do SDK usa reflection para serializar/deserializar structs
de/para o formato DynamoDB. A tag `dynamodbav` define qual nome usar no DynamoDB —
sem ela, usaria o nome do campo Go (com maiúscula), o que quebraria queries de outros
clientes e dificulta a leitura no console AWS.

**Por que `CreatedAt` e `LastUpdated` são `string` e não `time.Time`:**
DynamoDB não tem tipo nativo para timestamp. Armazenar como string RFC3339
(`"2026-02-26T14:00:00Z"`) mantém a legibilidade humana no console AWS e, mais
importante, preserva a **ordenabilidade lexicográfica** — dois timestamps RFC3339 em
ordem cronológica também estarão em ordem alfabética, o que o DynamoDB usa para
ordenar pelo SK.

**O design do SK do Comment:**

```
COMMENT#2026-02-26T14:00:00Z#01JTXYZ...
```

Três elementos separados por `#`:
1. `COMMENT` — prefixo que identifica o tipo de item (permite filtrar com `begins_with`)
2. Timestamp RFC3339 — garante ordenação cronológica nativa
3. ID único (futuro: ULID) — desempate quando dois comentários têm o mesmo timestamp

Isso resolve o problema de ordenação sem precisar de nenhum índice adicional.

---

### `internal/repository/dynamodb.go`

**O que faz:** encapsula toda comunicação com o DynamoDB.

**Por que isolar o DynamoDB em `repository/`:**
Essa é a fronteira mais importante da aplicação. Se amanhã quisermos trocar DynamoDB
por PostgreSQL, ou adicionar um cache Redis, a mudança fica confinada aqui. Os
`handlers` e `services` nunca importam o SDK da AWS diretamente — eles chamam métodos
da `DynamoClient`. Isso também facilita testes: podemos criar uma implementação fake
da `DynamoClient` para testes unitários sem subir um DynamoDB real.

**Por que `BaseEndpoint` em vez do `EndpointResolverWithOptions` antigo:**

```go
// Forma antiga — deprecated no SDK v2
customResolver := aws.EndpointResolverWithOptionsFunc(...)

// Forma atual — recomendada
dynamodb.NewFromConfig(awsCfg, func(o *dynamodb.Options) {
    o.BaseEndpoint = aws.String(cfg.DynamoDBEndpoint)
})
```

`EndpointResolverWithOptions` foi depreciado porque cada serviço AWS tem suas próprias
opções de endpoint agora. A nova abordagem é mais explícita — você configura o
endpoint diretamente nas options do serviço específico (DynamoDB), não em um resolver
global que intercepta todos os serviços.

**Por que `Client()` e `TableName()` são métodos e não campos públicos:**
Expor os campos como métodos (em vez de `db.Client` direto) dá flexibilidade para
no futuro adicionar lógica nesses acessos — como logging, métricas, ou validação —
sem mudar a interface que os callers usam.

---

### `internal/handlers/health.go`

**O que faz:** responde a `GET /health` com status do sistema.

**Por que retornar uma função em vez de ser um método:**

```go
func Health(db *repository.DynamoClient) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) { ... }
}
```

Esse padrão se chama **closure de handler** e é o idioma Go para injetar dependências
em handlers HTTP. A alternativa seria uma struct com método:

```go
type HealthHandler struct { db *repository.DynamoClient }
func (h *HealthHandler) ServeHTTP(w, r) { ... }
```

O closure é preferível para handlers simples porque é menos verboso e mantém a
assinatura padrão `http.HandlerFunc`. Para handlers muito complexos com muitas
dependências, a struct pode ser mais organizada.

**Por que `context.WithTimeout` de 2 segundos no ping do DynamoDB:**
O health check é chamado por load balancers e probes de Kubernetes com frequência
alta. Se o DynamoDB estiver lento (mas não morto), não queremos que o health check
fique bloqueado esperando — queremos falhar rápido e reportar `degraded`. 2 segundos
é um threshold razoável para uma operação que deveria levar milissegundos.

---

## 4. `pkg/` — Código exportável

**Por que `pkg/` e não `internal/`:**
Código em `pkg/` pode ser importado por qualquer módulo externo. Colocamos aqui os
clientes de API externa (`riotclient`, `discordclient`) porque eles são agnósticos
à nossa aplicação — poderiam ser usados em outros projetos Go sem nenhuma mudança.
É uma distinção semântica: `internal/` é "implementação da Bio.gg", `pkg/` é
"bibliotecas que a Bio.gg usa e que outros também poderiam usar".

O pacote `pkg/discordclient` será implementado nas próximas iterações.
`pkg/riotclient` está implementado — veja a seção abaixo.

---

---

## 4b. Novos pacotes em `internal/` (v0.2.0)

### `internal/session/session.go`

**Por que sessão stateless (cookie assinado) em vez de sessão server-side:**
Em sessões server-side (Redis, DynamoDB) o servidor precisa de uma leitura de banco
em *toda* requisição para validar o token. No cookie assinado a validação é pura
criptografia local — nenhuma rede envolvida. Para dados de sessão pequenos
(Discord ID + username + avatar URL) o cookie é a escolha certa.

**Formato do cookie:**
```
base64url(JSON) + "." + base64url(HMAC-SHA256(base64url(JSON), SECRET))
```

A verificação usa `hmac.Equal` em vez de `==` — diferença crítica: `==` em Go para
strings faz comparação de curto-circuito e vaza informação de tempo (timing attack).
`hmac.Equal` sempre compara os dois valores inteiros em tempo constante.

**Por que dois cookies (`bio_sess` e `bio_oauth_state`):**
O `bio_oauth_state` é descartado após um único uso (padrão CSRF one-time-token).
Separar permite restringir seu `Path` a `/auth`, limitando exposição. O `bio_sess`
é o token de longa duração (7 dias) acessível em todo o site.

---

### `internal/handlers/auth.go`

**Por que OAuth2 implementado manualmente e não com `golang.org/x/oauth2`:**
A biblioteca `golang.org/x/oauth2` é ótima para produção mas abstrai demais para
fins didáticos. Implementar manualmente os dois passos expõe o protocolo:

```
Passo 1 — Authorization Request (redirecionamento):
  GET discord.com/oauth2/authorize?client_id=...&state=...&scope=identify

Passo 2 — Token Exchange (POST server-to-server):
  POST discord.com/api/oauth2/token
  Content-Type: application/x-www-form-urlencoded
  Body: grant_type=authorization_code&code=...&redirect_uri=...

Passo 3 — Resource Request:
  GET discord.com/api/users/@me
  Authorization: Bearer <access_token>
```

O `Content-Type: application/x-www-form-urlencoded` no token exchange é uma
exigência da spec OAuth2 (RFC 6749 §4.1.3) — não JSON. Isso frequentemente
surpreende quem vê OAuth2 pela primeira vez.

**Por que `discordHTTPClient` com timeout explícito:**
`http.DefaultClient` não tem timeout. Uma chamada ao Discord com `http.DefaultClient`
pode bloquear uma goroutine indefinidamente se o servidor demorar. Com um `*http.Client`
próprio com `Timeout: 10s`, o pior caso é 10 segundos, não infinito.

**Por que `UpdateItem` com `if_not_exists` no `UpsertProfile`:**
`PutItem` substitui o item inteiro — um segundo login zeraria o campo `bio` que o
usuário preencheu. `UpdateItem` com `if_not_exists(createdAt, :n)` atualiza apenas
os campos desejados e só cria `createdAt` se ainda não existir, tornando a operação
verdadeiramente idempotente.

---

### `internal/handlers/profile.go`

**Por que retornar JSON puro em vez de renderizar HTML:**
Separar API (JSON) de apresentação (HTML/frontend) é a arquitetura correta para um
projeto que eventualmente terá um frontend React/Next.js. O servidor Go não precisa
saber nada sobre CSS ou templates — ele serve dados, o cliente renderiza.

---

### `internal/repository/profile.go`

**Single Query = todos os dados do perfil:**
```
PK = USER#alice → retorna: PROFILE#alice, LINK#twitter, LINK#riot, COMMENT#...
```

DynamoDB ordena os itens pelo SK lexicograficamente na resposta do Query. Como os
comentários têm SK = `COMMENT#<RFC3339>#<id>`, eles chegam **em ordem cronológica**
sem nenhum `sort` em memória — a ordenação vem grátis do banco.

**Por que `switch` em vez de `if-else` no loop de desserialização:**
Em Go, `switch` com múltiplos `case` é mais legível que `if-else if-else if`. Mais
importante: o compilador gera uma jump table quando os cases são strings constantes
— O(1) em vez de O(n) verificações. Com dezenas de itens por usuário, isso importa.

---

## 4c. `pkg/riotclient/` — Worker Pool (ponto central de concorrência)

### `pkg/riotclient/client.go`

**Por que `golang.org/x/time/rate` e não um ticker manual:**
O token bucket de `rate.NewLimiter(15, 5)` significa: reponha 15 tokens por segundo,
com burst máximo de 5. `limiter.Wait(ctx)` bloqueia a goroutine até um token estar
disponível — sem `time.Sleep`, sem busy-polling, sem goroutine desperdiçada. O `ctx`
garante que um cancelamento de contexto desbloqueie a espera imediatamente.

Token bucket vs. leaky bucket:
- **Token bucket** (o que usamos): permite bursts curtos (até `burst` tokens) e depois
  volta à taxa sustentada. Ideal para APIs que aceitam pequenas rajadas ocasionais.
- **Leaky bucket**: processa a taxa exata, sem bursts. Mais justo mas menos eficiente
  para cargas irregulares.

**Por que `X-Riot-Token` e não `Authorization: Bearer`:**
A Riot API usa um header customizado `X-Riot-Token` em vez do padrão OAuth2. Isso
é uma decisão de design deles — não há razão técnica especial, mas o código precisa
refletir a API exata.

**Por que `errors.Is` é o padrão correto para verificar erros sentinela:**

```go
// ✓ Correto — funciona mesmo com erros encapsulados (fmt.Errorf("...: %w", err))
if errors.Is(err, riotclient.ErrNotFound) { ... }

// ✗ Frágil — quebra se o erro foi wrapped em algum nível
if err.Error() == "riotclient: account not found" { ... }
```

### `pkg/riotclient/workerpool.go`

**O padrão fan-out / fan-in com canais:**

```
                     ┌─ worker 1 ─┐
Submit → jobs chan ──┤─ worker 2 ─├──→ results chan → Results()
                     └─ worker N ─┘
```

Cada worker é uma goroutine que lê do canal `jobs` e escreve no canal `results`.
O canal é a fronteira de sincronização — não há mutexes, não há variáveis globais.

**Por que `sync.WaitGroup` e não apenas fechar `results`:**
`wg.Wait()` garante que todas as goroutines terminaram *antes* de fechar o canal
`results`. Fechar um canal com goroutines ainda escrevendo nele causa `panic: send on
closed channel`. O WaitGroup é o mecanismo correto para esperar N goroutines.

**O padrão double-select no worker:**
```go
select {
case <-ctx.Done():       // sair se contexto cancelado
    return
case job, ok := <-wp.jobs:
    if !ok { return }    // sair se canal fechado (Shutdown chamado)
    result := wp.process(ctx, job)
    select {
    case wp.results <- result:  // enviar resultado
    case <-ctx.Done():          // ou sair se ctx cancelado enquanto esperava
        return
    }
}
```

O select interno no envio do resultado é necessário porque `wp.results <- result`
pode bloquear se o consumidor estiver lento. Sem o `case <-ctx.Done()` interno,
cancelar o contexto não seria suficiente para parar o worker — ele ficaria bloqueado
tentando enviar para um canal não consumido.

**Por que `Shutdown()` fecha `jobs` e não envia um sinal especial:**
Fechar um canal é o idioma Go para "não haverá mais valores". Qualquer goroutine
fazendo `range` ou verificando `ok` no receive (`job, ok := <-jobs`) detecta o
fechamento imediatamente. É a forma idiomática de finalizar múltiplos consumidores
com uma única operação.

---

## 5. `docker-compose.yml`

**Por que dois serviços e não só o DynamoDB:**

- `dynamodb-local` — o banco em si. Usa `-sharedDb` para que uma única base de dados
  seja compartilhada independente de qual região ou credencial o cliente usa. Sem
  essa flag, cada combinação de região+credencial teria sua própria base, o que
  causaria confusão em desenvolvimento.

- `dynamodb-admin` — interface web para inspecionar tabelas e itens visualmente.
  Essencial para depurar o Single Table Design, onde um `scan` completo na tabela
  mostra todos os tipos de item misturados.

**Por que volume nomeado (`dynamodb_data`) e não bind mount:**
Um volume nomeado é gerenciado pelo Docker e persiste entre `docker-compose down` e
`docker-compose up`. Um bind mount (ex.: `./data:/home/dynamodblocal/data`) também
funcionaria, mas criaria uma pasta `data/` no seu repositório que precisaria de um
`.gitignore`. O volume nomeado mantém o repositório limpo.

---

## 6. `Makefile`

**Por que Makefile e não scripts shell:**
`make` está disponível em qualquer sistema Unix/WSL sem instalação adicional.
Os targets documentam os comandos "oficiais" do projeto — novos desenvolvedores
precisam apenas rodar `make` para ver o que podem fazer. Scripts shell teriam o
mesmo efeito, mas o Makefile tem a vantagem do target `make dev` poder depender
de outros targets (`docker-up`) de forma declarativa.

**Por que `.PHONY`:**
Por padrão, `make` verifica se existe um arquivo com o nome do target. Se existisse
um arquivo chamado `run`, o comando `make run` não executaria nada. `.PHONY` diz ao
`make` que esses targets são sempre comandos, nunca arquivos.

---

## 7. Decisões de dependências

### Por que `chi` e não `net/http` puro ou Gin/Fiber

| Opção | Por que não |
|---|---|
| `net/http` puro | Não tem agrupamento de rotas, parâmetros de URL (`/u/:username`) nem middleware chain. Teríamos que reimplementar tudo. |
| `Gin` | Popular, mas usa reflection pesada internamente e tem uma API que difere bastante do padrão `net/http`. Cria dependência de um estilo de código específico. |
| `Fiber` | Alta performance, mas **não é compatível com `net/http`** — usa fasthttp por baixo. Qualquer middleware da comunidade que aceita `http.Handler` não funciona. |
| **`chi`** | 100% compatível com `net/http` — qualquer `http.Handler` da stdlib ou da comunidade funciona direto. Roteamento por parâmetro, middleware chain, agrupamento de rotas. Zero-overhead. |

O princípio aqui é: **ficar o mais perto possível da stdlib**. Se um dia `chi` for
abandonado, migrar para outro roteador compatível com `net/http` é trivial.

### Por que `aws-sdk-go-v2` e não v1

O SDK v1 (`github.com/aws/aws-sdk-go`) entrou em modo de manutenção. O v2 foi
reescrito para ser mais idiomático em Go moderno: sem ponteiros desnecessários em
tipos simples, `context.Context` em todas as operações (permite cancelamento e
timeout em cada chamada), e configuração composável por funções em vez de structs
gigantes.

---

## 8. Histórico de decisões

### 2026-02-27 — Correção de travamento no `make migrate` (hotfix)

**Sintoma:** `make migrate` ficava travado sem retornar erro.

**Causa 1 — `.env` não carregado automaticamente.**
O Makefile executa `go run ./cmd/migrate` sem `source .env`. Variáveis não
exportadas no shell não chegam ao processo. Solução: `godotenv.Load()` no início de
ambos os entrypoints. O `godotenv` ignora silenciosamente a ausência do arquivo,
então não quebra em produção onde as vars vêm da IAM Role/ECS.

**Causa 2 — Comentários inline no `.env.example`.**
Linhas como `ENV=local   # "local" | "production"` explodem quando lidas com
`export $(cat .env | xargs)` — o shell não interpreta o `#` como comentário nesse
contexto. Solução: comentários sempre em linha própria.

**Causa 3 — AWS SDK retenta conexão recusada com backoff exponencial.**
Sem Docker rodando, `localhost:8000` retorna `connection refused` imediatamente,
mas o SDK faz 3 tentativas com delay crescente (~15s total). Parece travamento.
Solução: `HTTPClient` com `Timeout: 3s` nas options do cliente DynamoDB — falha
visível em 3 segundos em vez de retry silencioso por 15s.

---

### 2026-02-26 — Auth + CRUD + Worker Pool (v0.2.0)

**Contexto:** fundação pronta, primeira iteração de funcionalidade real.

**Decisão 1: OAuth2 sem `golang.org/x/oauth2`.**
O fluxo do Discord é apenas 2 chamadas HTTP POST/GET. Implementar manualmente
expõe a mecânica do protocolo (form-encoded body, Bearer token, state CSRF) em vez
de esconder atrás de abstrações. Adicionaremos a lib quando precisarmos de refresh
automático de tokens.

**Decisão 2: `UpdateItem` + `if_not_exists` para upsert do perfil.**
A alternativa `PutItem` sobrescreve o item inteiro. Usuário que personalizou o `bio`
perderia os dados a cada login. `UpdateItem` é a ferramenta certa para "mesclar"
dados novos com campos existentes sem ler o item antes.

**Decisão 3: Sessão stateless (signed cookie) sem Redis/DynamoDB.**
Para um MVP não há justificativa para adicionar um segundo banco (Redis) ou uma
leitura de DynamoDB por requisição só para validar sessão. A sessão contém apenas
dados não-sensíveis (username, avatar URL) — não tokens OAuth2.

**Decisão 4: Worker Pool com 3 goroutines como padrão.**
Riot API dev key: 20 req/s. Com 3 workers e o token bucket em 15 req/s, cada worker
opera em ~5 req/s médio. Suficiente para atualizar perfis em background sem risco de
rate limiting. Número configurável ao construir o pool.

---

### 2026-02-26 — Setup inicial (v0.1.0)

**Contexto:** projeto zerado, precisávamos de uma fundação que validasse tanto o
ambiente Go quanto a infraestrutura DynamoDB Local ao mesmo tempo.

**Decisão:** criar servidor HTTP e `cmd/migrate` juntos, não em etapas separadas.

**Motivo:** a abordagem "HTTP primeiro, banco depois" cria uma falsa sensação de
progresso — o servidor sobe, mas não faz nada útil sem o banco. Fazendo os dois
juntos, a primeira execução de `make dev` já valida toda a stack: Go compilando,
Docker rodando, DynamoDB acessível, tabela criada, endpoint `/health` respondendo
com `"dynamodb":"ok"`. Feedback completo na primeira tentativa.

**Alternativa considerada:** usar o DynamoDB oficial da AWS desde o início.

**Por que rejeitada:** a Riot API key e as credenciais Discord levam tempo para
aprovar. Bloquear o desenvolvimento de infraestrutura nesses aprovações não faz
sentido. O DynamoDB Local é binariamente compatível com o real — a única mudança
para produção é remover `DYNAMO_ENDPOINT` do `.env`.
