# CLAUDE.md

Guía operativa para agentes que trabajen en este repositorio. Documentación larga:
`CONTRIBUTING.md`, `docs/01-informe-analisis.md` y `docs/02-arquitectura.md`.

## Qué es
Z-UI: panel web para administrar una flota de proxies ZenithProxy. Es un fork de
3x-ui del que se quitó todo lo de VPN/Xray. Los proxies se enlazan con el plugin
Z-LK (repositorio aparte, `../z-lk`) mediante un WebSocket saliente (zenlace).

## Stack
- Backend: Go (`module z-ui`), Gin, GORM. SQLite por defecto
  (`/etc/z-ui/z-ui.db`), PostgreSQL opcional (`ZUI_DB_TYPE` / `ZUI_DB_DSN`).
  El driver SQLite usa cgo: `CGO_ENABLED=0` no compila.
- Frontend: React 19 + Ant Design 6 + Vite 8 + TypeScript en `frontend/`,
  compilado a `internal/web/dist/` (ignorado por git) y embebido con `embed.FS`.

## Mapa del repo
- `main.go` — punto de entrada y CLI `z-ui` (`run`, `setting`, `cert`, `migrate-db`).
- `internal/config/` — variables `ZUI_*`; `config.Repo` (origen de actualizaciones,
  `-X z-ui/internal/config.Repo=...` en release).
- `internal/database/` + `model/` — esquema GORM y migraciones.
- `internal/zenlace/` — tokens de vinculación, alta (`/zenlace/enroll`), hub
  WebSocket (`/zenlace/ws`), credenciales por proxy (solo hash en BD).
- `internal/bw/` — betterWaking: modelo de cola, clasificador de desconexiones,
  planificador por grupos (maxPlaytime / spread / together / staggered).
- `internal/vcapi/` — cliente de la API pública de la cola de 2b2t.
- `internal/web/` — servidor Gin.
  - `controller/fleet.go` — API de proxies, grupos, tokens, comandos y betterWaking.
  - `service/` — `proxy.go`, `betterwaking.go`, ajustes, estado del servidor.
  - `translation/` — 14 JSON de i18n compartidos con el frontend.
- Raíz: `install.sh`, `update.sh`, `z-ui.sh` (menú `z-ui`), unidades
  `z-ui.service.*`, `z-ui.rc`, `tools/set-repo.sh`.

## Reglas
- No cambiar el diseño heredado de 3x-ui (layout, componentes, login): solo el contenido.
- El marcador `OWNER/z-ui` se sustituye con `tools/set-repo.sh`; no lo cambies a mano.
- Los mensajes y prompts de `install.sh` deben seguir siendo los de 3x-ui (renombrados).
- Una clave i18n nueva va en los 14 archivos de `internal/web/translation/`.
  Interpolación con llaves simples `{var}`.
- Cambios de modelo → migración en `internal/database/`.
- betterWaking nunca actúa sobre un proxy no seleccionado, sin conexión con el
  panel o con prioridad; desconecta de uno en uno y no tira colas avanzadas.
- Comentarios: máximo 2 líneas por bloque, explicando el porqué.
- Commits convencionales: `tipo(área): resumen` + cuerpo con el porqué.

## Compilar y verificar
Un clon nuevo no tiene `internal/web/dist/`: ejecuta `make dist-stub` (o
`npm run build` en `frontend/`) antes de `go build`.

    make verify    # go vet + oxlint + tsc + go test + vitest + build
    make lint-sh   # shellcheck de los scripts

Tras `npm run build`, reinicia `go run .`: con `ZUI_DEBUG=true` el HTML sale del
FS embebido y JS/CSS del disco.
