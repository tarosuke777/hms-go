# HMS Go API

Go API for HMS authentication. Login credentials are checked against the
MariaDB/MySQL `user` table using Spring-compatible `{bcrypt}` password hashes.
Access and refresh JWTs use the configured shared secret.

## Endpoints

| Method | Path | Description |
| --- | --- | --- |
| `POST` | `/api/auth/login` | Authenticate and return access and refresh tokens |
| `POST` | `/api/auth/passkeys/registration/options` | Start passkey registration (access token required) |
| `POST` | `/api/auth/passkeys/registration/verify` | Verify and save a passkey (access token required) |
| `GET` | `/api/auth/passkeys/credentials` | List the authenticated user's passkeys |
| `DELETE` | `/api/auth/passkeys/credentials/{credentialId}` | Delete one of the authenticated user's passkeys |
| `POST` | `/api/auth/passkeys/authentication/options` | Start discoverable passkey authentication |
| `POST` | `/api/auth/passkeys/authentication/verify` | Verify a passkey and return access and refresh tokens |
| `GET` | `/api/users` | List users (administrators only) |
| `GET` | `/api/users/{id}` | Get a user (administrators only) |
| `POST` | `/api/users` | Register a user (administrators only) |
| `PUT` | `/api/users/{id}` | Update a user (administrators only) |
| `GET` | `/api/artists` | List the authenticated user's artists |
| `GET` | `/api/artists/{id}` | Get an artist owned by the authenticated user |
| `POST` | `/api/artists` | Register an artist for the authenticated user |
| `PUT` | `/api/artists/{id}` | Update an artist owned by the authenticated user |
| `DELETE` | `/api/artists/{id}` | Delete an artist owned by the authenticated user |
| `GET` | `/api/casts` | List the authenticated user's casts |
| `GET` | `/api/casts/{id}` | Get a cast owned by the authenticated user |
| `POST` | `/api/casts` | Register a cast for the authenticated user |
| `PUT` | `/api/casts/{id}` | Update a cast owned by the authenticated user |
| `DELETE` | `/api/casts/{id}` | Delete a cast owned by the authenticated user |
| `GET` | `/api/movies` | List the authenticated user's movies with optional filters |
| `GET` | `/api/movies/{id}` | Get a movie owned by the authenticated user |
| `POST` | `/api/movies` | Register a movie for the authenticated user |
| `PUT` | `/api/movies/{id}` | Update a movie owned by the authenticated user |
| `DELETE` | `/api/movies/{id}` | Delete a movie owned by the authenticated user |
| `GET` | `/api/movie-genres` | List movie genre codes and labels |
| `GET` | `/api/game-videos` | List game videos with filters and pagination |
| `GET` | `/api/game-videos/{id}` | Get a game video and its file URL |
| `GET` | `/api/game-videos/titles` | List distinct game video titles |
| `GET` | `/api/game-videos/names` | List distinct game video names, optionally filtered by title |
| `GET` | `/api/game-videos/map` | Map game video IDs to titles |
| `GET` | `/api/game-videos/target-map` | Map game video IDs to display labels |
| `GET` | `/api/authors` | List the authenticated user's authors |
| `GET` | `/api/authors/{id}` | Get an author owned by the authenticated user |
| `POST` | `/api/authors` | Register an author for the authenticated user |
| `PUT` | `/api/authors/{id}` | Update an author owned by the authenticated user |
| `DELETE` | `/api/authors/{id}` | Delete an author owned by the authenticated user |
| `GET` | `/api/books` | List the authenticated user's books with optional filters |
| `GET` | `/api/books/{id}` | Get a book owned by the authenticated user |
| `POST` | `/api/books` | Register a book for the authenticated user |
| `PUT` | `/api/books/{id}` | Update a book owned by the authenticated user |
| `DELETE` | `/api/books/{id}` | Delete a book owned by the authenticated user |
| `GET` | `/api/book-reading-logs` | List the authenticated user's book reading logs |
| `GET` | `/api/book-reading-logs/{id}` | Get a book reading log owned by the authenticated user |
| `POST` | `/api/book-reading-logs` | Create a book reading log |
| `PUT` | `/api/book-reading-logs/{id}` | Update a book reading log |
| `DELETE` | `/api/book-reading-logs/{id}` | Delete a book reading log |
| `GET` | `/api/training-menus` | List the authenticated user's training menus |
| `GET` | `/api/training-menus/{id}` | Get a training menu owned by the authenticated user |
| `POST` | `/api/training-menus` | Create a training menu |
| `PUT` | `/api/training-menus/{id}` | Update a training menu |
| `DELETE` | `/api/training-menus/{id}` | Delete a training menu |
| `GET` | `/api/trainings` | List the authenticated user's training records |
| `GET` | `/api/trainings/{id}` | Get a training record |
| `POST` | `/api/trainings` | Record a training |
| `PUT` | `/api/trainings/{id}` | Update a training record |
| `DELETE` | `/api/trainings/{id}` | Delete a training record |
| `GET` | `/api/tasks` | List the authenticated user's tasks |
| `GET` | `/api/tasks/{id}` | Get a task owned by the authenticated user |
| `POST` | `/api/tasks` | Create a task |
| `PUT` | `/api/tasks/{id}` | Update a task |
| `DELETE` | `/api/tasks/{id}` | Delete a task |
| `GET` | `/api/target-areas` | List target area IDs and labels |
| `GET` | `/api/activity-logs` | List the authenticated user's activity logs |
| `GET` | `/api/activity-logs/{id}` | Get an activity log owned by the authenticated user |
| `POST` | `/api/activity-logs` | Create an activity log |
| `PUT` | `/api/activity-logs/{id}` | Update an activity log |
| `DELETE` | `/api/activity-logs/{id}` | Delete an activity log |
| `GET` | `/api/activity-log-target-types` | List activity log target types |
| `GET` | `/api/coding-logs` | List the authenticated user's coding logs |
| `GET` | `/api/coding-logs/{id}` | Get a coding log owned by the authenticated user |
| `POST` | `/api/coding-logs` | Create a coding log |
| `PUT` | `/api/coding-logs/{id}` | Update a coding log (current version required) |
| `DELETE` | `/api/coding-logs/{id}` | Delete a coding log |
| `GET` | `/api/music` | List the authenticated user's music |
| `GET` | `/api/music/{id}` | Get music owned by the authenticated user |
| `POST` | `/api/music` | Register music for the authenticated user |
| `PUT` | `/api/music/{id}` | Update music owned by the authenticated user |
| `DELETE` | `/api/music/{id}` | Delete music owned by the authenticated user |
| `GET` | `/healthz` | Process health check |
| `GET` | `/swagger/index.html` | Swagger UI |
| `GET` | `/openapi.json` | OpenAPI 3 document generated from the Huma routes and Go types |

Example login request:

```sh
curl -X POST http://localhost:8080/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"user","password":"YOUR_PASSWORD"}'
```

Passkey registration requires the access token from login. The options response
contains a `sessionId` and `publicKey` options object; send both that session ID
and `credential.toJSON()` to the verify endpoint. Authentication uses the same
two-step pattern, but does not require a username. A successful verification
returns the same JWT response shape as password login. Ceremony sessions are
stored server-side, expire, and can only be consumed once.

Registration verification expects
`{"sessionId":"...","credential":credential.toJSON(),"label":"Laptop"}`;
authentication verification expects
`{"sessionId":"...","credential":credential.toJSON()}`.

The browser can pass the returned options to
`PublicKeyCredential.parseCreationOptionsFromJSON()` or
`PublicKeyCredential.parseRequestOptionsFromJSON()`, and send the resulting
credential's `toJSON()` output as the `credential` field. Registration and
credential management endpoints require `Authorization: Bearer <access-token>`.

The credential repository uses the existing `webauthn_credentials` table from
Spring's `WebAuthnCredentialEntity` (`user_id`, `credential_id`, `public_key`,
`count`, `label`, and `attestation_object`). It does not create or require a
second credential table. The entity has no ceremony-session storage, so the API
expects a separately provisioned `webauthn_sessions` table for short-lived,
single-use challenges. It must provide `session_id_hash` (32-byte primary key),
nullable `user_id`, `ceremony_type`, JSON `session_data`, and `expires_at`, with
an index on `expires_at`. The API does not include a migration for this table.

Set the relying-party configuration for the browser-facing Next.js origin:

```sh
WEBAUTHN_RP_ID=localhost
WEBAUTHN_RP_NAME=HMS
WEBAUTHN_ALLOWED_ORIGINS=http://localhost:3000
```

`WEBAUTHN_RP_ID` is the domain only (no scheme or port); allowed origins are
comma-separated full origins and are also used for API CORS. Use HTTPS and the
production domain outside local development. If all three variables are unset,
passkey endpoints remain registered but return `503`; partial configuration
prevents the API from starting.
The Docker Compose production default allows both `https://sp.hms.home.arpa`
and `https://api.hms.home.arpa` so the frontend and Swagger UI can call the API.

Tokens expire after 24 hours (access) and 30 days (refresh). Set `JWT_SECRET`
to the same value as the Spring application when the services need to validate
each other's tokens.

User management requests require an administrator access token in the
`Authorization: Bearer <access-token>` header. User creation accepts `name`,
`password`, and an optional `role` (`ADMIN` or `GENERAL`, defaulting to
`GENERAL`). Passwords must be 4-20 ASCII alphanumeric characters. User updates
accept `name`, `role`, and the current `version`; `password` is optional and is
left unchanged when omitted. Responses never include password hashes.

Artist requests require a valid access token. Artist lists and item operations
are scoped to the authenticated user's ID; ownership and audit IDs are never
accepted from the request body. Artist updates require the current `version`.

Author requests require a valid access token and are scoped to the authenticated
user. Updates require the current `version`.

Book requests require a valid access token and are scoped to the authenticated
user. The list endpoint accepts optional `genre` (numeric code), `authorId`, and
`isAdult` filters. Genre codes are `1` (TECHNICAL), `2` (MANGA), `3` (NOVEL),
`4` (PHOTO_BOOK), and `99` (OTHER). Create and update requests accept `name`,
`authorId`, `genre` as a code, `isAdult`, and optional `link` and `note`; updates
also require the current `version`.

Book-reading-log requests require a valid access token and are scoped to the
authenticated user. `GET /api/book-reading-logs` accepts an optional `bookId`
filter. Create and update requests accept `bookId`, `readDate` in `YYYY-MM-DD`
format, and optional `memo`; the book must belong to the authenticated user.
Updates require the current `version`.

Training and training-menu requests require a valid access token and are scoped
to the authenticated user. Training dates use `YYYY-MM-DD`; training records
may include `trainingMenuId`, `weight`, `reps`, and `sets`. Training-menu
`targetAreaId` values come from `GET /api/target-areas`. Updates require the
current `version`.

Task requests require a valid access token and are scoped to the authenticated
user. Status codes are `1` (TODO), `2` (COMPLETED), and `3` (CANCELLED);
category codes are `1` (IMMEDIATE) and `2` (BACKLOG); importance and urgency
codes are `1` (HIGH) and `2` (LOW). `GET /api/tasks` accepts optional `status`
and `category` filters. Updates require the current `version`.

Activity-log requests require a valid access token and are scoped to the
authenticated user. Dates use `YYYY-MM-DD`. `targetType` accepts `BOOK`,
`VIDEO`, or `GAME_VIDEO`; `targetId` must refer to an owned book/movie or an
existing game video. Legacy `MOVIE` values are normalized to `VIDEO`. Updates
require the current `version`.

Music requests require a valid access token and are scoped to the authenticated
user's ID. `GET /api/music` accepts an optional `artistId` query parameter to
filter by associated artist. Create and update requests accept `name`, optional
`artistId`, and optional `link`; updates also require the current `version`.
The API controls audit IDs and returns the associated artist ID.

Cast requests require a valid access token and are scoped to the authenticated
user. Create and update requests accept `name` and optional `link`; updates
also require the current `version`. Movie requests follow the same ownership
and version rules, accept an optional `castId`, `link`, and `note`, and require
a genre code (`1` for REAL, `2` for ANIME, or `99` for OTHER). `GET /api/movies`
accepts optional `castId`, `genre`, and `isAdult` filters. A movie can only
reference a cast owned by the authenticated user. `GET /api/movie-genres`
returns the available genre codes and Japanese labels.

Game video endpoints require a valid access token and use the `game_videos`
table. The list supports exact `title` and `name` filters and zero-based
`page`/`size` pagination (defaults: page 0, size 10; maximum size: 100).
Create requests accept `title`, optional `name`, `fileName`, and
`fileCreatedAt`. Updates accept `title` and optional `name`; file information
cannot be changed, and updates require the current `version`. The API controls audit IDs. Each
video response includes `videoUrl`, composed from `fileName` and the file-server settings rather than read from the database.
Set `GAME_VIDEO_FILE_SERVER_BASE_URL` and `GAME_VIDEO_VIDEOS_PATH` to override
the defaults from the Spring configuration. Titles, names, title maps, and
target-label maps are also available through their respective endpoints.
`GET /api/game-videos/max-file-created-at` returns the greatest `fileCreatedAt`
value, or `null` when the table is empty.

## Run locally

The server requires a MariaDB/MySQL database using the HMS schema. The Spring
`local` profile uses an in-memory H2 database, which cannot be shared with this
separate Go process.

Configure either `MYSQL_DSN` or the individual connection settings:

```sh
export MYSQL_DSN='hms:DB_PASSWORD@tcp(127.0.0.1:13306)/hms?parseTime=true'
export JWT_SECRET='YOUR_SHARED_JWT_SECRET'
go run ./cmd/server
```

Alternatively, unset `MYSQL_DSN` and set `MYSQL_HOST`, `MYSQL_DATABASE`,
`MYSQL_USER`, and `MYSQL_PASSWORD` (or `MYSQL_PASSWORD_FILE`). `MYSQL_PORT`
defaults to `3306`. The JWT secret can be supplied as `JWT_SECRET` or
`JWT_SECRET_FILE`.

Run checks with:

```sh
go test ./...
go vet ./...
```

These checks also run in GitHub Actions for pull requests targeting `main`.

## Docker Compose

The Compose setup expects an existing external Docker network named
`home_network` and a database container reachable as `home-db-mariadb` on that
network. Create the network if needed, and attach the database container to it:

```sh
docker network create home_network
```

Update the `file:` paths under `secrets` in `docker-compose.yml` for your host.
The files must contain the database root password, HMS database-user password,
and JWT secret. The API container only receives the HMS database-user password
and JWT secret; it does not need the database root password. The mounted secret
files must be readable by the container's non-root UID `65532`.

Build and start the API:

```sh
docker compose up --build -d
```

The API is published on port `8080` by default. Set `HMS_GO_PORT` to change the
host port. View logs or stop the service with:

```sh
docker compose logs -f hms-go-api
docker compose down
```
