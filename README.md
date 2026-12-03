<p align="center">
  <img alt="Z-UI" src="./frontend/public/icons/z-ui-512.png" width="128">
</p>

<p align="center">
  <a href="https://github.com/diegogarciarojo/zui/releases"><img src="https://img.shields.io/github/v/release/diegogarciarojo/zui" alt="Release"></a>
  <a href="https://github.com/diegogarciarojo/zui/actions"><img src="https://img.shields.io/github/actions/workflow/status/diegogarciarojo/zui/release.yml.svg" alt="Build"></a>
  <a href="#"><img src="https://img.shields.io/github/go-mod/go-version/diegogarciarojo/zui.svg" alt="GO Version"></a>
  <a href="https://github.com/diegogarciarojo/zui/releases/latest"><img src="https://img.shields.io/github/downloads/diegogarciarojo/zui/total.svg" alt="Downloads"></a>
  <a href="https://www.gnu.org/licenses/gpl-3.0.en.html"><img src="https://img.shields.io/badge/license-GPL%20V3-blue.svg?longCache=true" alt="License"></a>
</p>

**Z-UI** es un panel web de código abierto para administrar una flota de proxies
[ZenithProxy](https://github.com/rfresh2/ZenithProxy) desde un solo lugar. Cada proxy se enlaza al panel con el plugin
**[Z-LK](https://github.com/diegogarciarojo/zlk)** y, a partir de ahí, todo lo que harías por Discord se hace desde el panel:
ver el estado, ejecutar comandos y repartir las conexiones con **betterWaking** para que cada cuenta juegue el máximo
tiempo posible.

Es un fork de [3x-ui](https://github.com/MHSanaei/3x-ui): conserva su diseño (mismo layout, componentes, login, temas y
menú de terminal) y sustituye todo lo relacionado con VPN/Xray por la gestión de ZenithProxy.

> [!IMPORTANT]
> Proyecto de uso personal. Respeta las normas de los servidores en los que juegas.

## Características

- **Proxies** — cada proxy enlazado aparece con su nombre y avatar de Discord, estado (`469 / 592 - ETA: 30:00:33`,
  `2b2t [03:12:45]`, `Disconnected`…), IP pública, prioridad, tiempo restante de sesión y la salida de `.status`.
- **Grupos** — organiza los proxies (p. ej. por base, granja o cuenta de AWS) y dale a cada grupo su propio modo de
  betterWaking.
- **betterWaking** — planificador de conexiones basado en la ETA real de la cola de 2b2t:
  - solo gestiona los proxies que tú eliges; nunca toca un proxy que no esté hablando con el panel;
  - desconecta de uno en uno y nunca tira una cola que esté a punto de terminar;
  - detecta desconexiones inesperadas (reinicios de 2b2t, expulsiones, caídas de red) y replanifica poco a poco;
  - excluye automáticamente las cuentas con **prioridad** (detección fiable + interruptor manual);
  - modos por grupo: `maxPlaytime` (la mayor parte del tiempo), `spread` (siempre hay alguna en línea),
    `together` (todas a la vez) y `staggered` (en fila con separación fija), con horas ancla opcionales
    (p. ej. 16:00 en America/Mexico_City);
  - cada decisión queda registrada con su motivo en la línea de tiempo.
- **Admin ZenithProxy** — formularios generados a partir del árbol de comandos que exporta cada proxy: todo lo que
  permiten los comandos de Discord (activeHours, whitelist, friends, via, autoreply…), en uno o varios proxies a la
  vez, con consola y vista previa del comando. Si ZenithProxy añade comandos u opciones, aparecen solos.
- **Zenlace** — un único token con usos ilimitados y validez configurable; un proxy enlazado no caduca nunca y solo
  se desvincula desde el panel.
- **Sin puertos abiertos en los proxies** — Z-LK abre una conexión WSS saliente hacia el panel, así que funciona con
  instancias EC2 repartidas en varias cuentas de AWS.
- **Panel instalable (PWA)**, **2FA** y **API REST con tokens**, heredados de 3x-ui.
- **Almacenamiento flexible** — SQLite (por defecto) o PostgreSQL.
- **14 idiomas** con temas claro y oscuro.

## Inicio rápido

```bash
bash <(curl -Ls https://raw.githubusercontent.com/diegogarciarojo/zui/main/install.sh)
```

Para instalar una versión concreta, añade su etiqueta (p. ej. `v0.1.0`):

```bash
bash <(curl -Ls https://raw.githubusercontent.com/diegogarciarojo/zui/main/install.sh) v0.1.0
```

Para instalar la build de desarrollo (pre-release por commit de `main`, no estable), usa `dev-latest`:

```bash
bash <(curl -Ls https://raw.githubusercontent.com/diegogarciarojo/zui/main/install.sh) dev-latest
```

Durante la instalación se generan un usuario, una contraseña y una ruta de acceso aleatorios. Al terminar, ejecuta
`z-ui` para abrir el menú de gestión, desde el que puedes arrancar/parar el servicio, ver o restablecer las
credenciales, gestionar certificados SSL y más.

Cada archivo de release se publica con su suma `.sha256`. Tanto `install.sh` como el actualizador la verifican y
abortan si no coincide.

### Instalación desatendida

El instalador también funciona **sin preguntas** (cloud-init, user-data de EC2): define `ZUI_NONINTERACTIVE=1`
(o ejecútalo sin TTY). Genera credenciales aleatorias y las guarda en `/etc/z-ui/install-result.env`.
Variables opcionales: `ZUI_USERNAME`, `ZUI_PASSWORD`, `ZUI_PANEL_PORT`, `ZUI_WEB_BASE_PATH`, `ZUI_SSL_MODE`,
`ZUI_DOMAIN`, `ZUI_DB_TYPE`, `ZUI_DB_DSN`.

## Enlazar los proxies (Z-LK)

1. Instala el plugin [Z-LK](https://github.com/diegogarciarojo/zlk) en cada ZenithProxy (canal `java`): copia el `.jar` en
   `plugins/` y reinicia.
2. En Z-UI abre **Proxies → Zenlace**, elige la validez del token y pulsa **Generar**.
3. En cada proxy (Discord, terminal o in-game) ejecuta:

   ```
   .zLK zenlace <token>
   ```

4. El proxy aparece en el panel al instante. Para quitarlo, usa **Desvincular** en la página de Proxies.

> [!NOTE]
> Los proxies deben poder llegar al panel por HTTPS. Si usas un certificado autofirmado, el token incluye su huella y
> el plugin lo fija (*pinning*). Abre el puerto del panel en el Security Group de la instancia de Z-UI, no en las de
> los proxies.

## Menú de gestión `z-ui`

```
╔────────────────────────────────────────────────╗
│  Z-UI Panel Management Script                 │
│  0. Exit Script                               │
│────────────────────────────────────────────────│
│  1. Install                                   │
│  2. Update                                    │
│  3. Update to Dev Channel (latest commit)     │
│  4. Update Menu                               │
│  5. Legacy Version                            │
│  6. Uninstall                                 │
│────────────────────────────────────────────────│
│  7. Reset Username & Password                 │
│  8. Reset Web Base Path                       │
│  9. Reset Settings                            │
│  10. Change Port                              │
│  11. View Current Settings                    │
│────────────────────────────────────────────────│
│  12. Start                                    │
│  13. Stop                                     │
│  14. Restart                                  │
│  15. Check Status                             │
│  16. Logs Management                          │
│────────────────────────────────────────────────│
│  17. Enable Autostart                         │
│  18. Disable Autostart                        │
│────────────────────────────────────────────────│
│  19. SSL Certificate Management               │
│  20. Cloudflare SSL Certificate               │
│  21. Firewall Management                      │
│  22. SSH Port Forwarding Management           │
│  23. PostgreSQL Management                    │
│────────────────────────────────────────────────│
│  24. Enable BBR                               │
│  25. Speedtest by Ookla                       │
│  26. Librespeed                               │
╚────────────────────────────────────────────────╝
```

También acepta subcomandos: `z-ui start|stop|restart|status|settings|enable|disable|log|update|legacy|install|uninstall`.

## Plataformas soportadas

**Sistemas operativos:** Ubuntu, Debian, Armbian, Fedora, CentOS, RHEL, AlmaLinux, Rocky Linux, Oracle Linux,
Amazon Linux, Virtuozzo, Arch, Manjaro, Parch, openSUSE (Tumbleweed / Leap) y Alpine.

**Arquitecturas:** `amd64` · `386` · `arm64` (aarch64) · `armv7` · `armv6` · `armv5` · `s390x`.

## Base de datos

- **SQLite** (por defecto) — un único archivo en `/etc/z-ui/z-ui.db`. Sin configuración; de sobra para decenas de proxies.
- **PostgreSQL** — el instalador puede instalarlo localmente o usar un DSN existente.

El backend se elige con variables de entorno (el instalador las escribe en `/etc/default/z-ui`):

```
ZUI_DB_TYPE=postgres
ZUI_DB_DSN=postgres://zui:clave@127.0.0.1:5432/zui?sslmode=disable
```

Para migrar una instalación SQLite existente a PostgreSQL:

```bash
z-ui migrate-db --dsn "postgres://zui:clave@127.0.0.1:5432/zui?sslmode=disable"
# luego define ZUI_DB_TYPE y ZUI_DB_DSN en /etc/default/z-ui y reinicia:
systemctl restart z-ui
```

## Variables de entorno

| Variable | Descripción | Por defecto |
| --- | --- | --- |
| `ZUI_DB_TYPE` | Base de datos: `sqlite` o `postgres` | `sqlite` |
| `ZUI_DB_DSN` | Cadena de conexión PostgreSQL | — |
| `ZUI_DB_FOLDER` | Carpeta del archivo SQLite | `/etc/z-ui` |
| `ZUI_DB_MAX_OPEN_CONNS` / `ZUI_DB_MAX_IDLE_CONNS` | Pool de conexiones PostgreSQL | — |
| `ZUI_PORT` | Fuerza el puerto del panel | — |
| `ZUI_INIT_WEB_BASE_PATH` | Ruta web inicial en el primer arranque | `/` |
| `ZUI_SKIP_HSTS` | Omite HSTS (TLS terminado en un proxy inverso) | `false` |
| `ZUI_LOG_LEVEL` | `debug`, `info`, `notice`, `warning`, `error` | `info` |
| `ZUI_LOG_FOLDER` | Carpeta de logs | `/var/log/z-ui` |
| `ZUI_DEBUG` | Modo depuración | `false` |

La lista completa y comentada está en [`.env.example`](.env.example).

## Usar tu propio repositorio

El código usa el marcador `diegogarciarojo/zui` para las URLs de instalación y actualización. Antes de publicar, sustitúyelo
por tu repositorio:

```bash
tools/set-repo.sh tu-usuario/z-ui
```

Las releases se generan con el workflow **Release Z-UI** al subir una etiqueta `vX.Y.Z`; el binario toma el
repositorio de GitHub que lo compila como origen de actualizaciones.

## Compilar desde el código

```bash
cd frontend && npm ci && npm run build && cd ..
go build -o z-ui .
```

Detalles para desarrollo en [CONTRIBUTING.md](CONTRIBUTING.md). El análisis y la arquitectura del proyecto están en
[`docs/`](docs/).

## Idiomas

La interfaz está disponible en 14 idiomas:

English · فارسی · العربية · 中文（简体） · 中文（繁體） · Español · Русский · Українська · Türkçe · Tiếng Việt · 日本語 · Bahasa Indonesia · Português (Brasil) · Slovenčina

## Agradecimientos

- [3x-ui](https://github.com/MHSanaei/3x-ui) de MHSanaei y colaboradores (GPL-3.0): base del panel, diseño e instalador.
- [ZenithProxy](https://github.com/rfresh2/ZenithProxy) de rfresh2 (AGPL-3.0).
- [ZenithProxyWebAPI](https://github.com/rfresh2/ZenithProxyWebAPI) y [ZenithProxyChatControl](https://github.com/rfresh2/ZenithProxyChatControl): referencias para ejecutar comandos desde un plugin.

## Licencia

[GPL-3.0](LICENSE), la misma que 3x-ui.
