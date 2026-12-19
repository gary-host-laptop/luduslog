# Agent Guidelines

## Build

- UI components live in `components/` and `internal/web/` as
  [shadcn-templ](https://shadcn-templ.com) `.templ` files. The generated
  `*_templ.go` files and the built CSS/JS under `assets/` are committed so a
  plain `go build ./...` works.
- After changing `.templ` files or `assets/css/globals.css`, run `task build`
  (or `go tool templ generate ./components ./internal/web && npm run build:css &&
  go build -o luduslog ./cmd/luduslog`). `task css`, `task templ`, `task test`
  are available too.
- All page styling lives in Tailwind utilities and shadcn-templ components.
  Theme tokens and base element styles are in `assets/css/globals.css`; do not
  add a separate hand-written stylesheet.

## Local preview server

- The local preview runs on `:8099`. After every code, template, or static asset
  change, rebuild `./luduslog` and restart `./luduslog serve` so the preview
  always reflects the latest changes. Verify the server responds with HTTP 200.

## Git etiquette

### Issues

- Assign every issue to an owner before starting work. Unless told otherwise,
  assign it to the maintainer, [@gary-host-laptop](https://github.com/gary-host-laptop).
- Reference related issues in discussion rather than creating duplicate issues.

### Commits

- Reference the issue number in the commit message when one applies, for example
  `Fix review byline alignment (#24)`.
- Keep commits focused on the issue or task they describe.
- Do not force-push or rewrite published history.
- Do not add AI attribution, tool footers, or `Co-Authored-By` co-author
  trailers to commits. The maintainer handles AI disclosure separately.

### Closing issues

- Do not close an issue until its change is committed and successfully pushed
  to the remote.
- After a successful push, comment on the issue with the commit SHA and a short
  summary of what landed.
- Only then close the issue.
- If the push fails, leave the issue open and report the failure.
