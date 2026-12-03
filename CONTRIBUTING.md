# Contribuir a Z-UI

## Requisitos

- Go (versión de `go.mod`) y un compilador C: el driver SQLite usa cgo, así que
  `CGO_ENABLED=0` no compila.
- Node (versión de `.nvmrc`) y npm.
- Opcional: `make`, `shellcheck`.

## Puesta en marcha

```bash
cp .env.example .env          # entorno local sin root (ZUI_DEBUG=true)
cd frontend && npm ci && npm run build && cd ..
go run .                      # panel en http://localhost:2053
```

Para desarrollar la interfaz con recarga en caliente, arranca primero el panel
Go y luego `cd frontend && npm run dev` (Vite en :5173, hace proxy a :2053).
Después de un `npm run build` reinicia `go run .`: el HTML se sirve desde el FS
embebido en el binario.

## Comprobaciones antes de un commit

```bash
make verify     # go vet + oxlint + tsc + go test + vitest + build
make lint-sh    # shellcheck de install.sh, update.sh, z-ui.sh
```

Sin `make`:

```bash
go vet ./... && go test ./...
cd frontend && npm run lint && npm run typecheck && npm test && npm run build
```

## Convenciones

- Commits convencionales: `tipo(área): resumen`, con cuerpo explicando el porqué.
- Textos de interfaz en `internal/web/translation/*.json` (14 idiomas); una
  clave nueva va en todos. Interpolación con llaves simples `{var}`.
- Cambios de modelo de base de datos → migración en `internal/database/`.
- El diseño de la interfaz es el de 3x-ui: reutiliza sus componentes y estilos
  antes de crear otros nuevos.
- La arquitectura está descrita en `docs/02-arquitectura.md`.
