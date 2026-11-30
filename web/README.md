# Web

Solid 2 web app for Studdy Buddy, using `@solidjs/vite-plugin` start mode,
Tailwind CSS 4, and solid-ui components. The Go API lives in `../server/server`.

## Stack

| Package                  | Version | Role                                                    |
| ------------------------ | ------- | ------------------------------------------------------- |
| `solid-js`               | 2.0.4   | UI runtime                                              |
| `@solidjs/web`           | 2.0.4   | DOM renderer and web entry points                       |
| `@solidjs/vite-plugin`   | 3.0.1   | Start mode, file routes, SSR, server entry               |
| `@solidjs/router`        | 2.0.1   | File-system routing                                     |
| `tailwindcss`            | 4.3.5   | Styling, through `@tailwindcss/vite`                    |
| `solidui-cli`            | 1.0.0   | CLI for adding solid-ui components                      |

The official `@solidjs/start` package currently targets Solid 1. This app uses
the start mode in `@solidjs/vite-plugin` to keep Solid 2, SSR, file routes, and
solid-ui components on compatible versions.

## Commands

```sh
pnpm install
pnpm dev        # http://localhost:3000, streaming SSR
pnpm build      # dist/client, dist/server/server.js, dist/server/node.js
pnpm start      # run the built Node server
pnpm serve      # vite preview of the build
pnpm test       # vitest
pnpm typecheck  # tsc --noEmit
pnpm lint       # oxlint
```

Copy `.env.example` to `.env` to change the public app name.

## Structure

```text
env.ts                    typed client env schema
vite.config.ts            start mode, file routes, Tailwind
src/
  App.tsx                 application root: router and page shell
  Document.tsx            HTML document shell
  router.ts               one router instance from the file-route manifest
  routes/
    index.tsx             /
    [...404].tsx          catch-all with a 404 status
  components/ui/          solid-ui components you own
  lib/utils.ts            cn() helper for class merging
  solid-ui.css            generated theme tokens; do not edit
  App.css                 Tailwind import and app styles
```

Add a page by creating a file under `src/routes`. Add a solid-ui component
with:

```sh
pnpm dlx solidui-cli@latest add <component>
```

## Styling

Tailwind 4 is loaded through the Vite plugin, not PostCSS. `src/App.css`
imports Tailwind and the generated `src/solid-ui.css` theme. Put app-specific
styles in `src/App.css`; `src/solid-ui.css` is rewritten by the CLI.

## Deployment

`pnpm build` writes:

- `dist/client` for static assets.
- `dist/server/server.js` for a web `Request -> Response` handler.
- `dist/server/node.js` for the ready-to-run Node server.

`pnpm start` runs the Node server on `PORT` (default `3000`). Set
`VITE_APP_NAME` at build time; `VITE_` values are embedded in the bundle.
