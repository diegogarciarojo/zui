# Frontend de Z-UI

React 19 + Ant Design 6 + TypeScript + Vite 8. Dos bundles — `index.html`
(SPA del panel, rutas `/panel/*`) y `login.html` (login + 2FA) — compilados en
`../internal/web/dist/` y embebidos en el binario Go con `embed.FS`.

El diseño (layout, menú lateral, tarjetas, login, temas) es el de 3x-ui; el
contenido se sustituyó por la gestión de ZenithProxy.

## Desarrollo

```bash
npm ci
npm run dev        # Vite en :5173, hace proxy al panel Go en :2053 (arráncalo antes)
```

## Comprobaciones

```bash
npm run lint       # oxlint (incluye reglas de accesibilidad)
npm run typecheck  # tsc --noEmit
npm test           # vitest
npm run build      # genera ../internal/web/dist
```

## Estructura

| Carpeta | Contenido |
|---|---|
| `src/pages/index` | Overview: estado del servidor y tarjeta de la flota |
| `src/pages/groups` | Grupos y su modo de betterWaking |
| `src/pages/proxies` | Proxies, token de zenlace, `.status`, eventos |
| `src/pages/betterwaking` | Ajustes generales, modelo de cola, planes por grupo |
| `src/pages/zenith` | Admin ZenithProxy con formularios del árbol de comandos |
| `src/pages/settings` | Ajustes del panel |
| `src/components/zenith` | Embed de comandos, etiqueta de fase, editor de betterWaking |
| `src/api/fleet.ts` | Consultas y mutaciones de la API de flota |
| `src/lib/zenith` | Formato y árbol de comandos de ZenithProxy |

Los textos están en `../internal/web/translation/*.json` (14 idiomas,
interpolación `{var}`).
