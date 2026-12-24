# LudusLog

<img src="screenshots/home.png" alt="LudusLog home page, logged out" width="900">

LudusLog is a self-hostable, federated video game diary: log what you play, rate
games on a five-star or ten-point scale, write reviews, keep journals and
sessions, build lists, and follow other players across the fediverse.

It is a single Go binary with an embedded SQLite database, server-rendered HTML,
and progressive enhancement with htmx, hyperscript, and a small local script.
Every page and form works with JavaScript disabled. All styles, scripts, and
icons are local: there is no CDN and no external service required to run it.
Generated templates and CSS are committed, so a plain Go build works. Changing
the UI needs the templ tool and Tailwind CSS (see the build task below).

## Quick start

```sh
cp config.example.toml config.toml
# edit base_url and session_key
go run ./cmd/luduslog migrate
go run ./cmd/luduslog seed         # optional sample games
go run ./cmd/luduslog admin create you you@example.com
go run ./cmd/luduslog serve
```

Open <http://localhost:8080>. The first account created through the web UI also
becomes an administrator.

Build a binary:

```sh
CGO_ENABLED=0 go build -o luduslog ./cmd/luduslog
```

If you change `.templ` files or Tailwind sources, run `task build` (or
`go tool templ generate ./components ./internal/web && npm run build:css`) to
regenerate the committed assets.

## Screenshots

<table>
  <tr>
    <td align="center"><a href="screenshots/games.png"><img src="screenshots/games.png" width="420" alt="Game catalog"></a><br><sub>Game catalog</sub></td>
    <td align="center"><a href="screenshots/game.png"><img src="screenshots/game.png" width="420" alt="Game page"></a><br><sub>Game page</sub></td>
  </tr>
  <tr>
    <td align="center"><a href="screenshots/reviews.png"><img src="screenshots/reviews.png" width="420" alt="Reviews"></a><br><sub>Reviews</sub></td>
    <td align="center"><a href="screenshots/lists.png"><img src="screenshots/lists.png" width="420" alt="Public lists"></a><br><sub>Public lists</sub></td>
  </tr>
  <tr>
    <td align="center"><a href="screenshots/feed.png"><img src="screenshots/feed.png" width="420" alt="Feed and composer"></a><br><sub>Feed and composer (logged in)</sub></td>
    <td align="center"><a href="screenshots/log-editor.png"><img src="screenshots/log-editor.png" width="420" alt="Log editor"></a><br><sub>Log editor</sub></td>
  </tr>
  <tr>
    <td align="center"><a href="screenshots/list-editor.png"><img src="screenshots/list-editor.png" width="420" alt="List editor"></a><br><sub>List editor</sub></td>
    <td align="center"><a href="screenshots/profile.png"><img src="screenshots/profile.png" width="420" alt="User profile"></a><br><sub>User profile</sub></td>
  </tr>
  <tr>
    <td align="center"><a href="screenshots/login.png"><img src="screenshots/login.png" width="420" alt="Log in page"></a><br><sub>Log in page</sub></td>
    <td></td>
  </tr>
</table>

## Features

- **Games** with editions, bundles, platforms, tags, companies and countries,
  relations, covers, release dates, shelves, and IGDB-backed metadata.
- **Feed** for reviews, play sessions, and posts, with replies, likes, boosts,
  reports, and a composer for sessions, reviews, and replies.
- **Logging and ratings** per playthrough: statuses (played count, playing,
  backlog, wishlist, abandoned, replayed), a five-star or ten-point scale with
  one rating per game, review titles and bodies with spoilers, replay/mastered
  flags, platforms, ownership, dates, playtime, difficulty, and drafts.
- **Log editor** with Log, Journal, Review, and Library tabs; custom cover URL,
  collection details (platform, ownership, storefront, edition), add to lists,
  and delete-all.
- **Journals and sessions** with calendar, activity and list journal views,
  multi-day play sessions, notes, and privacy.
- **Library** views and profile shelves for playing, backlog, wishlist, played,
  and abandoned games.
- **Reviews and comments** with mentions, safe Markdown, likes, replies, and
  boosts.
- **Lists and folders**, ordered and ranked, with covers, tags, display modes,
  public/unlisted/private visibility, likes, and a game picker.
- **Profiles** with display names, shelves, favourites, yearly goal, badges,
  stats, yearly recaps, social links, followers, and a separated Library view.
- **Notifications**, blocking, reporting, moderation roles (user/mod/admin), and
  a moderation queue in the admin area with audit logging.
- **Admin and catalog tools**: editable instance settings for safe, non-secret
  values; federation controls and domain blocks; a game catalog editor.
- **Uploaded avatars and headers** with PNG/JPEG/WebP validation, local re-encoding, and automatic resizing.
- **Imports and exports**: Backloggd JSON/CSV import with IGDB catalog fill, JSON/CSV export, and a backup command.
- **Security**: CSRF protection, secure session cookies on HTTPS, rate-limited
  login, validated uploads, safe Markdown, strict federation URL checks, and
  email header validation.
- **ActivityPub**: actors, WebFinger, NodeInfo, HTTP signatures, a signed
  delivery queue, inbox/outbox, followers/following collections, remote actor
  cache, domain blocks, audience-aware collections, notes for reviews, and game
  activity collections. Federation can be disabled or limited to an allowlist.

## Commands

| Command | Purpose |
| --- | --- |
| `luduslog serve` | Run migrations and start the HTTP server. |
| `luduslog migrate` | Apply embedded migrations. |
| `luduslog seed` | Insert sample games, badges, and a news post. |
| `luduslog admin create <user> <email> [password]` | Create an admin account. |
| `luduslog backup <file.db>` | Write a consistent SQLite backup. |
| `luduslog export-user <user> [out.json]` | Export a user's logs and lists. |
| `luduslog igdb sync [--limit N] [--offset N]` | Import/update games from IGDB (default page size 200). |
| `luduslog igdb fetch --id N \| --slug S \| --search "title"` | Fetch one game on demand. |
| `luduslog import backloggd <export> --user <name> [--no-fetch]` | Import a Backloggd library, fetching missing games from IGDB. |
| `luduslog version` | Print the version. |
| `luduslog help` | Print command usage. |

All commands accept `-config path/to/config.toml`.

## Documentation

- [Architecture](docs/architecture.md) — packages, data flow, templates.
- [Federation](docs/federation.md) — ActivityPub surface and delivery.
- [Deployment](docs/deploy.md) — reverse proxy, backups, upgrades, TLS.
- [Contributing](docs/contributing.md) — code style and tests.
- [Decisions](docs/decisions.md) — ambiguous choices and their rationale.
- [IGDB](docs/igdb.md) — attribution, metadata, sync, and on-demand fetch.
- [Instance settings](docs/settings.md) — the editable allowlist and restart boundary.
- [Importing](docs/import.md) — Backloggd exports, status mapping, and idempotency.

## License and attribution

LudusLog is released under the [GNU Affero General Public License v3.0](LICENSE).

Game metadata can be supplied by [IGDB](https://www.igdb.com/); when enabled the
footer displays attribution. Cover images are linked from the IGDB image CDN.
LudusLog's own code and branding are original to this project.
