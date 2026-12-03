# frontend/CLAUDE.md

Guía corta del frontend de Z-UI. Detalle en `frontend/README.md`.

## Qué es
React 19 + Ant Design 6 + Vite 8 + TypeScript (`vite.config.js`). Dos bundles,
emitidos a `internal/web/dist/` y embebidos en el binario Go:
- `index.html` — SPA del panel (`src/main.tsx`; react-router bajo `/panel`).
- `login.html` — login + 2FA (`src/entries/login.tsx`).
El alias `@` apunta a `src/`.

## Páginas
- `pages/index` — Overview (estado del servidor + tarjeta de flota).
- `pages/groups` — grupos y su configuración de betterWaking.
- `pages/proxies` — tabla de proxies, token de zenlace, `.status`, eventos.
- `pages/betterwaking` — ajustes generales, modelo de cola y planes.
- `pages/zenith` — admin ZenithProxy: formularios generados del árbol de comandos.
- `pages/settings` — ajustes del panel (heredado de 3x-ui).
Rutas en `src/routes/panelRoutes.tsx` (router, menú lateral y títulos leen esa lista).

## Datos
- Estado de servidor con TanStack Query; API de flota en `src/api/fleet.ts`.
- Lógica pura de ZenithProxy (formato, árbol de comandos) en `src/lib/zenith/`.

## Reglas
- Ant Design 6; respeta el diseño de 3x-ui. Sin Tailwind/shadcn.
- TS estricto; `any` prohibido por oxlint.
- oxlint con reglas a11y estrictas: iconos con `aria-hidden`, controles con
  `aria-label` o `htmlFor` + `id`, multi-select con `tagRender={selectTagRender}`,
  `Spin` con `aria-live="off"`, sin `setState` en efectos ni `Date.now()` en render
  (usa `useNowSeconds`).
- Textos en `internal/web/translation/<locale>.json` (14 idiomas), llaves simples `{var}`.

## Comandos
`npm run dev` (:5173, proxy al panel Go en :2053) · `npm run lint` ·
`npm run typecheck` · `npm test` · `npm run build`.
