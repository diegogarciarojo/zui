#!/usr/bin/env bash
# Sustituye el marcador OWNER/z-ui por el repositorio de GitHub que publicará Z-UI.
# Uso: tools/set-repo.sh tu-usuario/z-ui   (ejecútalo desde la raíz del repo)
set -euo pipefail

new="${1:-}"
if [[ ! "$new" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]]; then
    echo "Uso: $0 <usuario>/<repositorio>   (ej.: miusuario/z-ui)" >&2
    exit 1
fi

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

files=(
    install.sh
    update.sh
    z-ui.sh
    README.md
    internal/config/config.go
    frontend/src/lib/repo.ts
)

changed=0
for f in "${files[@]}"; do
    [[ -f "$f" ]] || continue
    if grep -q 'OWNER/z-ui' "$f"; then
        sed -i "s#OWNER/z-ui#${new}#g" "$f"
        echo "actualizado: $f"
        changed=$((changed + 1))
    fi
done

if [[ $changed -eq 0 ]]; then
    echo "No quedaba ningún OWNER/z-ui por sustituir."
else
    echo "Listo: ${changed} archivo(s) apuntan ahora a ${new}."
fi
