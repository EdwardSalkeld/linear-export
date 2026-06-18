# linear-export

A one-shot exporter for Linear issues into PostgreSQL.

It fetches issues from the Linear GraphQL API and upserts them into a
`linear_issues` table (one row per issue, with labels/comments/history stored as
JSONB). This was lifted out of the `scheduler` service, replacing its flat
markdown-file export with a database export, so it can run as a plain
cron-style one-shot job (a systemd timer on NixOS) instead of a long-lived
container.

## Usage

Configure via a `.env` file (see `.env.example`) or the process environment:

| Variable        | Description                                | Default     |
| --------------- | ------------------------------------------ | ----------- |
| `DB_HOST`       | PostgreSQL host (or unix socket directory) | `localhost` |
| `DB_PORT`       | PostgreSQL port                            | `5432`      |
| `DB_USER`       | PostgreSQL user                            |             |
| `DB_PASSWORD`   | PostgreSQL password (omit for peer auth)   |             |
| `DB_NAME`       | PostgreSQL database                        |             |
| `DB_SSLMODE`    | PostgreSQL SSL mode                        | `disable`   |
| `LINEAR_API_KEY`| Linear API key                             |             |

### Bulk export (default)

With no arguments, it exports every issue that is `Done` and was created more
than two weeks ago (matching the original behaviour) and upserts them into
`linear_issues`:

```sh
./linear-export
```

### Single issue

```sh
./linear-export -issue-id BN-123
```

## Database

The `linear_issues` table is expected to already exist:

```sql
CREATE TABLE IF NOT EXISTS linear_issues (
  id          text PRIMARY KEY,
  title       text,
  status      text,
  project     text,
  cycle       text,
  description text,
  labels      jsonb,
  comments    jsonb,
  history     jsonb,
  created_at  timestamptz,
  updated_at  timestamptz
);
```

## Build and test

```sh
go test ./...
go build -o linear-export .
```

## Docker

```sh
docker build -t linear-export .
docker run --rm --env-file .env linear-export
```
