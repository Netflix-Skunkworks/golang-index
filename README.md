# golang-index

golang-index is a service which serves a feed of new module versions for private modules hosted on GitHub Enterprise.
More detailed information about the response formats and other details can be found at https://index.golang.org/.

## Standing up postgres

Running the binary & tests requires standing up postgres:

```sh
export POSTGRES_USERNAME=postgres
export POSTGRES_PASSWORD=postgres
export POSTGRES_HOST=127.0.0.1
export POSTGRES_PORT=55432 # In case 5432 is in use already.
export POSTGRES_DB=index
docker run \
    -e POSTGRES_USERNAME=$POSTGRES_USERNAME \
    -e POSTGRES_PASSWORD=$POSTGRES_PASSWORD \
    -e POSTGRES_DB=$POSTGRES_DB \
    -p "$POSTGRES_PORT:5432" \
    -d postgres
```

## Running the app

```sh
# Stand up postgres.
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
migrate -source file://migrations -database "postgres://$POSTGRES_USERNAME:$POSTGRES_PASSWORD@$POSTGRES_HOST:$POSTGRES_PORT/$POSTGRES_DB?sslmode=disable" up

# Authenticate with a personal access token:
go run . -githubHostName=github.mycompany.net -githubAuthToken=...

# ...or with mutual TLS, optionally routing through a proxy that terminates it.
go run . \
    -githubHostName=github.mycompany.net \
    -githubBaseURL=https://gitproxy.mycompany.net \
    -githubTLSClientCertFile=/path/to/client.crt \
    -githubTLSClientKeyFile=/path/to/client.key \
    -githubTLSCACertFile=/path/to/ca.pem
```

## Choosing which owners to index

By default golang-index enumerates every account on the host and indexes their
Go repositories. That enumeration only exists on GitHub Enterprise Server; to
index elsewhere or to index a subset of owners, serve the inventory yourself:

```sh
go run . \
    -githubHostName=github.mycompany.net \
    -githubAuthToken=... \
    -githubOwnersURL=https://inventory.mycompany.net/github-owners
```

The URL serves a JSON array of owner entries, re-fetched every indexing
pass. Each entry names the headers requests concerning that owner should
carry, for a proxy in front of GitHub that routes or authenticates per
request:

```json
[
  {"login": "myorg", "headers": {"x-gitproxy-organization": "myorg"}},
  {"login": "otherorg", "headers": {"x-gitproxy-organization": "otherorg", "x-gitproxy-host": "ghe2"}}
]
```

Owners whose requests need no headers simply omit the `headers` field.
Typical uses: the proxy picks credentials per organization from an
organization header, and routes owners that live on another GitHub host (say
during a migration) from an additional host header on just their entries.

## Running tests

Running tests requires a running Postgres, with migrations run, and providing
environment variables as follows:

```sh
# Stand up postgres.
go test ./... -v # Note: tests run migrations automatically.
```

Connect to psql for debugging:

```sh
PGPASSWORD=$POSTGRES_PASSWORD psql -h $POSTGRES_HOST -p $POSTGRES_PORT -d index -U $POSTGRES_USERNAME
# Tip: List tables with \d. Quit with \q.
```
