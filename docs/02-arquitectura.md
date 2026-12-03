# Arquitectura — Z-UI, Z-LK y betterWaking

Este documento se apoya en el informe de análisis (`01-informe-analisis.md`); las referencias del tipo "análisis §6" apuntan a él.

## 1. Piezas y vocabulario

| Pieza | Qué es | Lenguaje / base |
|---|---|---|
| **Z-UI** | Panel web: proxys, grupos, betterWaking y administración de ZenithProxy | Fork de 3x-ui: Go + Gin + GORM, frontend React 19 + Ant Design 6 + Vite (sin cambios de tecnología ni de diseño) |
| **Z-LK** (Zenith Link) | Plugin de ZenithProxy que conecta cada proxy al panel | Java 21+ / Gradle, basado en `ZenithProxyExamplePlugin` |
| **zenlace** | Nombre del vínculo persistente y autenticado entre una proxy (Z-LK) y el panel (Z-UI). Es también el subcomando: `.zLK zenlace <token>` | Palabra inventada: *Zen*ith + *enlace* |
| **Token de zenlace** | El único token que generas en el panel y pegas en Discord. Sirve para enlazar todas las proxys que quieras hasta que vence | — |
| **Credencial de zenlace** | Secreto propio de cada proxy que el panel le entrega al enlazarla. Nunca lo ves ni lo usas. No vence | — |
| **betterWaking** | Planificador de Z-UI que decide cuándo juega cada cuenta sin prioridad | Go, dentro de Z-UI |

Uso: en el panel, **Proxys → Zenlace → Generar token** (eliges la validez: 1 h, 6 h, 24 h, 7 días o personalizada). En el canal de Discord de cada proxy: `.zLK zenlace <token>`. La proxy aparece en el panel en segundos.

## 2. Arquitectura de la comunicación

### 2.1 Requisitos que la condicionan

- Las 17 proxys están en **cuentas de AWS distintas**: no comparten VPC y no hay red privada común.
- No quieres abrir puertos nuevos en las instancias de las proxys ni tocar sus *security groups*.
- El panel tiene que poder **mandar órdenes** (comandos, desconexiones de betterWaking) en cualquier momento, no solo recibir datos.
- El enlace debe sobrevivir a reinicios, actualizaciones y cambios de configuración, sin que repitas nada.

### 2.2 Decisión: el plugin abre una conexión saliente WebSocket sobre TLS hacia el panel

```
 EC2 (cuenta AWS A)                         EC2 del panel (cuenta AWS X)
┌──────────────────────┐                   ┌─────────────────────────────────┐
│ ZenithProxy (java)   │   HTTPS/WSS 443   │ Z-UI (Go)                       │
│  └─ Z-LK  ───────────┼──────────────────►│  /<ruta-web>/zenlace/enroll     │
│     cliente WS       │   (saliente)      │  /<ruta-web>/zenlace/ws  ◄──────┼── navegador (tú)
└──────────────────────┘                   │  betterWaking · SQLite/Postgres │
 EC2 (cuenta AWS B) …  ─────────────────►  └─────────────────────────────────┘
```

**Por qué así:**

1. **Solo conexiones salientes desde las proxys.** Funciona entre cuentas de AWS distintas, detrás de NAT y sin tocar los *security groups* de las proxys. Solo el panel expone un puerto, el mismo del panel web.
2. **Mismo puerto y mismo certificado que el panel.** El instalador de 3x-ui ya configura Let's Encrypt (dominio o IP); el zenlace lo aprovecha. No hay un segundo servicio que asegurar.
3. **WebSocket bidireccional y persistente.** El panel envía órdenes al instante y el plugin envía cambios de estado al instante (cola, posición, desconexiones), sin sondeo y con muy poco tráfico.
4. **Sin dependencias nuevas en el plugin.** Java trae `java.net.http.HttpClient` y su `WebSocket`; el JSON se maneja con Gson, que ya viene con ZenithProxy. El `.jar` de Z-LK queda pequeño y sin conflictos con otros plugins.
5. **Alternativas descartadas.** Que el panel se conecte a cada proxy (como ZenithProxyWebAPI) obliga a abrir un puerto en 17 instancias y a gestionar 17 certificados. Una VPN o *peering* entre cuentas de AWS es caro y complejo. Un *broker* intermedio (MQTT, Redis) es una pieza más que mantener.

### 2.3 Enlace inicial (zenlace) y token único

**El token** que ves en el panel tiene este formato:

```
zlk1.<base64url(JSON)>      JSON = {"u":"https://panel.ejemplo.duckdns.org:2053/ruta/","i":"<id>","s":"<secreto>","p":"<pin SHA-256 del certificado o vacío>"}
```

- Incluye la **URL del panel**: no hay que configurar nada más en la proxy.
- `i` + `s` identifican el token. El panel guarda solo `SHA-256(s)`, su fecha de vencimiento y si fue revocado.
- `p` es opcional: el *fingerprint* SHA-256 del certificado del panel. Se incluye cuando el certificado es autofirmado, para que el plugin pueda validarlo sin una CA pública (protege contra *man-in-the-middle*). Con Let's Encrypt va vacío y se usa la validación normal de Java.
- **Un solo token activo:** generar uno nuevo revoca el anterior. No tiene límite de usos ni de proxys; su único límite es la validez que elijas.

**Secuencia:**

```
Discord: .zLK zenlace zlk1.xxxxx
   │
Z-LK ── POST /zenlace/enroll {token_id, token_secret, instanceId, username, uuid, versiones}
   │        Panel: ¿existe el token, coincide el hash, no está revocado, no venció?
   │        ├─ no → 401 {"error":"token vencido o inválido"} → Discord muestra el error
   │        └─ sí → crea la proxy, o reutiliza la existente si coincide instanceId o UUID de Minecraft
   │                 genera credencial = 32 bytes aleatorios; guarda SHA-256(credencial)
   │◄────── 200 {proxyId, credential, panelName}
Z-LK guarda en su configuración persistente (config/plugins/z-lk.json):
   panelUrl, certPin, proxyId, credential, instanceId
Z-LK ── abre WSS /zenlace/ws   Authorization: Bearer <proxyId>.<credential>
```

**Por qué se cambia el token por una credencial por proxy:**

- El token puede vencer sin afectar a las proxys ya enlazadas (lo pediste así).
- Si el token se filtra, solo sirve para enlazar proxys nuevas mientras esté vigente, y puedes revocarlo en un clic. Las credenciales individuales siguen intactas.
- Desvincular una proxy invalida solo su credencial.
- El panel guarda únicamente hashes: si alguien copiara la base de datos, no podría hacerse pasar por ninguna proxy.

### 2.4 Persistencia: el enlace no vence

| Evento | Qué pasa |
|---|---|
| Reinicio de ZenithProxy, de la instancia EC2, actualización de ZenithProxy o de Z-LK, cambios de configuración | Z-LK lee `z-lk.json` al cargar y vuelve a abrir el WebSocket con su credencial. No necesita el token. |
| El panel no responde (reinicio, caída, cambio de IP) | Z-LK reintenta con espera exponencial (2 s → 5 min, con *jitter*), para siempre. |
| El panel cambia de dominio o de puerto | Genera un token nuevo y repite `.zLK zenlace <token>`: el panel reconoce la proxy por su `instanceId`/UUID y conserva su historial, grupo y configuración. |
| **Desvincular desde el panel** | El panel borra la credencial. Si la proxy está conectada, recibe `{"t":"unlinked"}` y borra su configuración; si no lo está, al reconectar recibe `401 revoked` y hace lo mismo. Es la **única** forma de terminar un zenlace. |

`.zLK zenlace <token>` sobre una proxy ya enlazada reemplaza el enlace (por ejemplo, para pasarla a otro panel). Es una acción explícita tuya.

### 2.5 Seguridad

- **TLS obligatorio** salvo que lo desactives a propósito para pruebas locales (`http://` solo se acepta hacia `localhost`). Pin de certificado opcional.
- **Autenticación por proxy** con credenciales aleatorias de 256 bits, guardadas como hash y comparadas en tiempo constante.
- **Límite de intentos** en `/zenlace/enroll` (por IP) y registro de cada intento fallido.
- **Mínimo dato sensible:** Z-LK **nunca** envía el token de Discord, las cuentas de Microsoft/Minecraft ni el `config.json` completo. Envía estado, nombre, avatar y la salida de los comandos que tú ejecutas.
- **Órdenes:** el panel solo puede ejecutar comandos de ZenithProxy (los mismos que en Discord) y las directivas de betterWaking. No hay ejecución de *shell*.
- **Defensa en profundidad:** el plugin rechaza directivas automáticas de betterWaking si detecta que la cuenta tiene prioridad, aunque el panel se equivoque. Las acciones manuales tuyas sí se ejecutan.
- El acceso al panel sigue usando el inicio de sesión de 3x-ui (contraseña, 2FA opcional, límite de intentos y ruta web aleatoria).

### 2.6 Protocolo (mensajes JSON por el WebSocket)

Todos los mensajes tienen `"t"` (tipo). Las órdenes del panel llevan `"id"` y el plugin responde con `result` usando el mismo `id`.

| Dirección | `t` | Contenido |
|---|---|---|
| plugin → panel | `hello` | versiones (Z-LK, ZenithProxy, MC, plataforma), `instanceId`, hash del árbol de comandos |
| plugin → panel | `state` | estado completo (§2.7); al conectar, ante cada cambio y como mínimo cada 60 s |
| plugin → panel | `event` | `disconnect` (motivo, ¿estaba en cola?, posición, duración de la sesión, ¿lo pidió Z-LK?), `connect`, `queueStart`, `queueComplete`, `online`, `prio`, `restart`, `sessionWarning` |
| plugin → panel | `avatar` | PNG en base64 + hash, solo cuando cambia |
| plugin → panel | `result` | `{id, ok, embed:{title,description,color,fields[]}, lines[], error}` |
| plugin → panel | `tree` | árbol de comandos (§8) |
| panel → plugin | `welcome` | nombre del panel, hora del servidor |
| panel → plugin | `cmd` | `{id, line}`: ejecuta una línea de comando de ZenithProxy, p. ej. `activeHours off` |
| panel → plugin | `getTree` | pide el árbol de comandos |
| panel → plugin | `dir` | directiva de betterWaking (§6.6) |
| panel → plugin | `unlinked` | el panel desvinculó la proxy |

### 2.7 Estado que informa Z-LK

`username`, `uuid`, `discordName` (apodo efectivo del bot), `discordAvatarUrl`, `discordStatus` (`online`/`idle`/`dnd`/`offline`), `discordActivity` (p. ej. `469 / 592 - ETA: 30:00:33`), `connected`, `inQueue`, `online` (dentro del juego), `queuePosition`, `queuePrio`, `queueRegular`, `etaSeconds`, `onlineSeconds` (con queue skips), `sessionLimitSeconds`, `prio` (detectado por ZenithProxy), `autoReconnecting`, `autoReconnectEnabled`, `activeHoursEnabled`, `playerConnected`, `server`, `publicIp`, `proxyPort`, `holdUntil` (si betterWaking dejó la cuenta en espera), `lastDisconnectReason`, `zenithVersion`, `mcVersion`, `uptimeSeconds`.

El nombre, la foto y el estado se leen de la instancia JDA de ZenithProxy cuando el bot de Discord está activo. Si no lo está, Z-LK reproduce la lógica de `tickPresence()` (análisis §4), así que el panel muestra lo mismo que Discord.

### 2.8 Menú Proxys (antes "Clients")

Tabla con el mismo componente de 3x-ui: avatar + nombre de Discord, estado de Discord (el punto de color y el texto), ¿prioridad? (etiqueta + interruptor manual Automático/Sí/No), grupo, betterWaking (activo / en espera hasta HH:MM / excluida por prioridad), última vez visto, IP. Selección múltiple para: activar o desactivar betterWaking, asignar a un grupo, conectar, desconectar o desvincular. Por proxy: **Status** (salida de `.status`), **Comandos** (§8), **IP**, **Eventos** e **Info**.

## 3. Componentes de Z-UI

```
internal/
  zenlace/           servidor del zenlace: enroll, WS, sesiones, protocolo, hub de proxys
  bw/                betterWaking: estimador de cola, planificador, política, decisiones (puro y probado)
  vcapi/             cliente de api.2b2t.vc (cola, ecuación, límite de sesión, tablist/info)
  database/model/    Proxy, ProxyGroup, ZenlaceToken, ProxyEvent, CommandTree (+ User, Setting de 3x-ui)
  web/controller/    proxies.go, groups.go, zenlace.go, betterwaking.go (+ index, setting, server, login)
  web/job/           betterwaking_tick (cada 60 s), vcapi_refresh (cada 5 min), events_prune (diario)
frontend/src/pages/
  proxies/           antiguo "clients": tabla, modales Status / Comandos / IP / Info, zenlace
  groups/            grupos con su configuración de betterWaking
  betterwaking/      configuración general y línea de tiempo del plan
  index/             Overview: CPU/RAM del panel + cola de 2b2t (Prio, Regular, ETA) + resumen de proxys
  settings/, login/  los de 3x-ui (sin las secciones de VPN, suscripción y nodos)
```

Lo que se **elimina** de 3x-ui: xray, inbounds, outbounds, routing, suscripciones, nodos, hosts, MTProto, TUIC, AmneziaWG, WireGuard, PIA, WARP, fail2ban/IP Limit, geodata, reality, tráfico por cliente, MCP y los bots de Telegram, Discord, correo y WeChat (sus notificaciones eran de tráfico VPN).

## 4. Modelo de datos (nuevas tablas)

| Tabla | Campos clave |
|---|---|
| `proxies` | `id`, `instance_id`, `credential_hash`, `username`, `uuid`, `remark`, `group_id`, `bw_enabled`, `prio_mode` (`auto`/`yes`/`no`), `prio_detected`, `last_state` (JSON), `avatar_png`, `avatar_hash`, `public_ip`, `remote_ip`, `zenith_version`, `plugin_version`, `linked_at`, `last_seen_at`, `active_hours_backup` |
| `proxy_groups` | `id`, `name`, `remark`, `bw_enabled`, `bw_config` (JSON: modo, separación, horas ancla, zona horaria, presupuesto) |
| `zenlace_tokens` | `id`, `secret_hash`, `expires_at`, `created_at`, `revoked_at` |
| `proxy_events` | `id`, `proxy_id`, `at`, `kind`, `detail` (JSON); incluye las decisiones de betterWaking, con su motivo |
| `command_trees` | `zenith_version`, `hash`, `tree` (JSON) |

La configuración general de betterWaking se guarda en la tabla `settings` de 3x-ui (claves `bw*`).

## 5. Principios de betterWaking

Los números del análisis (§1.5 y §8) mandan:

1. **El promedio de cuentas en línea está fijado por la cola** (`8/(8+W)` por cuenta). betterWaking **no puede subirlo**; solo puede no bajarlo y decidir *cuándo* juega cada cuenta.
2. **Cada decisión tiene un costo en minutos de juego** y betterWaking siempre elige la más barata. Mover la próxima entrada de una cuenta:
   - **más tarde, Δ minutos:** cuesta Δ. La forma más barata es **retrasar la vuelta a la cola tras la expulsión de las 8 h** ("espera"), porque la cuenta iba a desconectarse de todas formas y no se tira ninguna cola.
   - **más temprano, Δ minutos:** solo se puede **acortando la sesión de juego actual** en Δ (sale antes, vuelve antes a la cola). Cuesta Δ de juego.
   - **reiniciar una cola:** cuesta todo lo que ya se invirtió en ella. **Solo se permite si la cola tiene menos de `resetMaxInvest` minutos** (defecto 15 min), es decir, si la cuenta acaba de entrar.
3. **Nunca tira una cola avanzada.** Las cuentas en cola con más de `resetMaxInvest` minutos invertidos son intocables. Su ajuste se pospone hasta su próxima expulsión natural.
4. **Presupuesto:** cada cuenta tiene un máximo de minutos sacrificables por día (defecto 60 min). Lo que no cabe se reparte en los ciclos siguientes. Es lo que hace que se acomode "solo" y sin sobresaltos.
5. **Gradual:** como mucho **una acción disruptiva** (desconexión) por grupo cada `actionCooldown` (defecto 10 min) y una por cuenta cada 6 h. Las esperas no son disruptivas y se pueden programar en paralelo.
6. **Solo actúa sobre lo que conoce:** una proxy cuyo zenlace está caído, o cuyo estado tiene más de 3 minutos de antigüedad, queda **congelada**. No se le mandan órdenes y no se supone que se desconectó de 2b2t. Se mantiene en el plan con su última fase conocida para que nadie le "robe" su lugar.
7. **Nunca** programa ni desconecta cuentas con prioridad (detectada o forzada en el interruptor), ni dentro de un grupo.
8. **No compite con ZenithProxy:** al activar betterWaking en una proxy, el panel ejecuta `activeHours off` (y guarda el valor anterior) y `autoReconnect on`. Las reconexiones rápidas de ZenithProxy (5 s) se respetan, porque conservan el lugar (análisis §6).

## 6. El algoritmo

### 6.1 Estado de cada cuenta

| Estado | Fuente | Datos |
|---|---|---|
| `PLAYING` | `online=true` | restante `r = límite − onlineSeconds` |
| `QUEUED` | `inQueue=true` | posición `p`, tiempo invertido `q` (desde `queueStart`) |
| `HELD` | `holdUntil > ahora` | hasta cuándo |
| `RECONNECTING` | `autoReconnecting` o desconexión de hace menos de 2 min | — |
| `IDLE` | desconectada sin espera y sin reconexión en curso | desde cuándo |
| `UNKNOWN` | zenlace caído o estado con más de 3 min | última fase conocida |
| `EXCLUDED` | prioridad, betterWaking desactivado o error de inicio de sesión | — |

### 6.2 Predicción de la próxima entrada al juego (`s_i`)

Con `L` = límite de sesión (API, hoy 8 h), `W(p)` = espera estimada desde la posición `p`, y `Wn` = espera de una cuenta que entra ahora (`W(longitud de la cola regular)`):

- `PLAYING`: la sesión actual es `[ahora − (L − r), ahora + r]`; la próxima entrada es `ahora + r + Wn`.
- `QUEUED`: `ahora + W(p)`.
- `HELD`: `holdUntil + Wn`.
- `IDLE`/`RECONNECTING`: `ahora + Wn`.

Ciclo: `C = L + Wn`.

### 6.3 Estimación de la cola (mejor que la ETA sola)

1. **Base:** la ecuación de 2b2t.vc, `W(p) = factor · p^pow` (refrescada cada hora).
2. **Corrección con tu flota:** para cada cuenta en cola se guarda `(hora, posición)`. La velocidad observada `v` es la mediana de `−Δposición/Δt` de la última hora entre todas tus cuentas en cola, ignorando saltos por reinicios. Si hay datos suficientes (≥ 2 cuentas, ≥ 20 min), `W(p) = 0.6 · p/v + 0.4 · factor·p^pow`.
3. Si no hay datos de la API ni de la flota, se usa la última ecuación conocida, o `199 · p^1.0` como respaldo (bastante más realista que el `0.84` de ZenithProxy).

### 6.4 Modos (objetivos)

| Modo | Para qué | Objetivo para la próxima entrada |
|---|---|---|
| `maxPlaytime` | Que cada cuenta juegue lo máximo posible | Ninguno: solo evita tiempo muerto (§6.5, regla A) |
| `spread` (**defecto del general**) | Repartir las cuentas para que siempre haya alguna en línea | Entradas separadas `C/n`, conservando el orden de la cola (FIFO) |
| `together` | Todas a la vez (una base, una granja) | La misma entrada para todas: la más cercana al promedio que menos cueste |
| `staggered` | En fila, con una separación fija | `ancla + k · separación` (p. ej. cada 30 min) |

`together` y `staggered` aceptan **horas ancla** opcionales (p. ej. 16:00 en America/Mexico_City). A diferencia de activeHours: como `C` suele durar más de 24 h, betterWaking elige **la próxima ocurrencia de la hora ancla que sea alcanzable al menor costo**, sin tirar colas. El grupo llega a la hora ancla en uno o varios ciclos, según el presupuesto.

**Asignación en `spread`:** se ordenan las cuentas por su fase `φ_i = s_i mod C`. Se prueban como desplazamiento base `θ0 = φ_i − i·C/n` para cada `i`, y se elige el que minimiza `Σ|d_i|`, con `d_i = envolver(θ0 + i·C/n − φ_i)` en `(−C/2, C/2]`. Conservar el orden evita "cruces" que costarían el doble.

**Tolerancia:** si `|d_i|` < 20 min o < 3 % de `C`, la cuenta se considera en su lugar.

### 6.5 Reglas de decisión (cada 60 s, por grupo y por el general)

Para cada cuenta, en orden de prioridad:

- **A. Tiempo muerto (todos los modos):** una cuenta `IDLE` durante más de 3 min sin espera programada → `connect`. Cubre `Login Failed` (ZenithProxy deja de reintentar), `autoConnect` apagado tras reiniciar la instancia, etc.
- **B. Retraso (`d_i > 0`)**, según el estado:
  - `PLAYING`: se programa una **espera tras la expulsión** de `min(d_i, presupuesto)`. No interrumpe nada. Se recalcula cada minuto y se envía al plugin, que la tiene lista aunque el panel esté caído cuando ocurra la expulsión.
  - `QUEUED` con `q < resetMaxInvest`: reinicio + espera `d_i − q` (si cabe en el presupuesto). Si no, nada: se pospone.
  - `QUEUED` con `q ≥ resetMaxInvest`: **nada** (se pospone a la próxima expulsión).
  - `IDLE`/`RECONNECTING`: espera de `d_i`.
- **C. Adelanto (`d_i < 0`)**, solo con una cuenta `PLAYING` y `|d_i| ≤ r`: se programa el **fin anticipado de la sesión** cuando el restante llegue a `|d_i|` (cuesta `|d_i|`, dentro del presupuesto). Si `|d_i| > r` o el presupuesto no alcanza, se adelanta lo posible y el resto queda para el ciclo siguiente.
- **D. Límites:** como mucho una acción disruptiva (reinicio de cola o fin anticipado) por grupo cada `actionCooldown`, empezando por la de mayor beneficio por minuto gastado; y una por cuenta cada 6 h.

Cada decisión queda en `proxy_events` con su motivo y su costo (p. ej. *"spread: retrasar 42 min tras la expulsión (presupuesto 18/60 min hoy)"*), y se ve en la línea de tiempo de betterWaking.

### 6.6 Directivas al plugin (y por qué el plugin las ejecuta solo)

| Directiva | Qué hace Z-LK |
|---|---|
| `hold {afterKickUntil}` | En la próxima desconexión **por fin de sesión**, cancela la reconexión automática y conecta a la hora indicada (máximo 24 h). Si la desconexión es de otro tipo (red, reinicio), no aplica la espera: reconecta normal. |
| `holdNow {until}` | Si está desconectada, no se conecta hasta esa hora (máximo 24 h). |
| `endSessionAt {remaining}` | Cuando el restante de la sesión llegue a ese valor, desconecta con el motivo `[betterWaking] …`, espera al menos 75 s (para que 2b2t no aplique el queue skip) y vuelve a conectar. |
| `requeue {wait}` | Desconecta (solo si la cola invertida es menor que el límite que manda el panel), espera `max(75 s, wait)` y conecta. |
| `connect` | Conecta si no está conectada. |
| `clear` | Borra las directivas pendientes. |

Ejecutarlas en el plugin hace que **una caída del panel no deje a las cuentas en un estado raro**: las esperas se cumplen y vencen solas, y sin directivas ZenithProxy se comporta exactamente como siempre. Todas las directivas son idempotentes y tienen vencimiento. El plugin las guarda en su configuración para respetarlas también tras un reinicio.

### 6.7 Cómo distingue los tipos de desconexión

Z-LK escucha `ClientDisconnectEvent` y lo clasifica antes de informar:

| Clase | Criterio |
|---|---|
| `bw` (provocada por betterWaking) | Motivo con el prefijo `[betterWaking]` |
| `sessionEnd` (fin de las 8 h) | No estaba en cola, `onlineDurationWithQueueSkip ≥ límite − 10 min`, o hubo `SessionTimeLimitWarning` en los últimos 15 min y el motivo no es de ZenithProxy |
| `manual` | `Manual Disconnect` (tú desde Discord o el panel) |
| `activeHours` | Prefijo `[Active Hours]` |
| `restart` | `ServerRestartingEvent` en los últimos 10 min o motivo con "restart" |
| `shutdown` | `Server closed.` (ZenithProxy se apaga) |
| `loginFailed` | `Login Failed` |
| `unexpected` | Todo lo demás: red, *timeout*, kicks, caídas de AWS |

## 7. Situaciones de 2b2t consideradas y cómo responde betterWaking

| # | Situación | Qué hace ZenithProxy | Respuesta de betterWaking |
|---|---|---|---|
| 1 | Fin normal de las 8 h | Reconecta a los 5 s, al final de la cola | Si había una espera programada, Z-LK la aplica; si no, sigue el ciclo. Es el momento preferido para ajustar sin costo de cola. |
| 2 | Corte breve de red o kick estando en el juego | Reconecta a los 5 s y suele volver con queue skip | Estado `RECONNECTING` durante 10 min: **ninguna decisión** sobre esa cuenta ni re-planificación del resto. Si volvió a la cola, se re-planifica solo esa cuenta. |
| 3 | Corte breve estando en la cola | Reconecta a los 5 s y probablemente conserva la posición | Igual que el 2. Se compara la posición antes y después para saber si la perdió. |
| 4 | Corte largo (instancia sin red, problema de AWS) | Reintenta; si falla el inicio de sesión, **se detiene** (`Login Failed`) | Mientras el zenlace esté caído: `UNKNOWN`, congelada. Al volver y encontrarla `IDLE`: regla A (conecta). |
| 5 | Reinicio del servidor principal de 2b2t | La manda a la cola y vuelve con queue skip | Evento `restart`: **pausa de 30 min** de acciones disruptivas en todos los grupos. Las esperas siguen. |
| 6 | Caída o reinicio del proxy de 2b2t (todos fuera) | Todos reconectan y hacen cola de nuevo | Detecta una **desconexión masiva** (≥ 50 % de las cuentas activas en 3 min, o la cola global en 0 o sin datos) → modo **tormenta**: congela todo hasta que la cola global vuelva a tener datos y pasen 20 min. Después re-planifica de forma gradual: el presupuesto diario impide un reacomodo brusco. |
| 7 | Reinicio de ZenithProxy o de la instancia EC2 | Si `autoConnect` está apagado, no conecta | Z-LK vuelve a enlazarse solo; si la cuenta queda `IDLE`, regla A. Si había una espera en curso, Z-LK la recupera de su configuración. |
| 8 | Actualización de ZenithProxy o de Z-LK | ZenithProxy actualiza solo en momentos seguros | Igual que el 7. El panel detecta la nueva versión y pide el árbol de comandos (§8). |
| 9 | El panel se reinicia o se cae | — | Las proxys siguen con sus directivas vigentes (con vencimiento) o con el comportamiento normal de ZenithProxy. Al volver, el panel espera 2 min para recibir el estado de todas antes de decidir. |
| 10 | Una proxy deja de comunicarse con el panel | — | `UNKNOWN`: no se asume nada sobre 2b2t ni se le mandan órdenes. Su última fase conocida se mantiene en el plan hasta 12 h; después se excluye del cálculo hasta que vuelva. |
| 11 | Desconexión manual tuya | No reconecta | `manual`: betterWaking **no la reconecta** (respeta tu decisión) hasta que la conectes o pulses "Devolver a betterWaking". |
| 12 | La cuenta compra prioridad (o le caduca) | `PrioStatusUpdateEvent` | Al detectar prioridad: `EXCLUDED` y se borran sus directivas. Si la pierde: vuelve al plan como una cuenta nueva. |
| 13 | ETA muy volátil (20 h → 90 h) | — | El plan se recalcula cada minuto con `C` actual. Como las acciones caras están limitadas por el presupuesto y la tolerancia, una variación de la ETA no provoca reinicios: solo cambia las esperas futuras. |
| 14 | activeHours encendido en una proxy administrada | — | Al activar betterWaking se apaga activeHours. Si lo vuelves a encender, el panel lo muestra como conflicto y betterWaking deja esa cuenta en `EXCLUDED` hasta que lo apagues. |
| 15 | Un jugador real usa la cuenta | — | Nunca hay acciones disruptivas sobre una cuenta con un jugador conectado al proxy (como `whilePlayerConnected off`). |
| 16 | Error de inicio de sesión de Microsoft persistente | `Login Failed` | Tras 3 intentos de la regla A sin éxito: `EXCLUDED` con aviso en el panel. |
| 17 | Primera instalación (nada acomodado) | — | betterWaking toma el estado real de cada cuenta y aplica las reglas con el presupuesto diario. Las cuentas en cola avanzada no se tocan; las que juegan reciben esperas; las que acaban de entrar a la cola pueden reiniciarse una por una. En pocos ciclos quedan repartidas, sin tirar colas. |

## 8. Adaptación automática a nuevas versiones de ZenithProxy

1. Z-LK construye el **árbol de comandos** a partir de `COMMAND.getCommands()`: para cada comando, el nombre, los alias, la categoría, la descripción, las líneas de uso y el árbol de Brigadier de `command.register()`, recorrido nodo por nodo. Cada nodo es un literal (subcomando) o un argumento con su tipo (`toggle` on/off, entero con mínimo y máximo, decimal, palabra, texto, coordenadas, etc.).
2. Envía el hash del árbol en el `hello`. Si el panel no tiene ese hash, pide el árbol (`getTree`) y lo guarda por versión de ZenithProxy.
3. El frontend **genera los formularios a partir del árbol**: eliges el comando y el subcomando, y cada argumento aparece con el control de Ant Design que le corresponde (Switch, InputNumber con límites, Input). Al abrir un comando, ejecuta su forma sin argumentos (p. ej. `activeHours`), que en ZenithProxy devuelve los valores actuales, y los muestra con el mismo estilo de los *embeds* de Discord.
4. Los comandos más usados (activeHours, whitelist, friends, via, autoReply, status) aparecen como **favoritos**, pero se construyen con el mismo mecanismo. Si una versión nueva agrega una opción a `activeHours`, aparece sola; si se elimina un comando, desaparece.
5. Siempre hay una **consola** para escribir cualquier línea de comando, como en Discord.

Así, cuando actualizas ZenithProxy, el panel muestra los comandos y opciones nuevos sin cambiar el código del panel ni del plugin.

## 9. Instalación y publicación

- **Z-UI** se instala igual que 3x-ui: `bash <(curl -Ls https://raw.githubusercontent.com/<tu-usuario>/z-ui/main/install.sh)`. El script es el de 3x-ui con el nombre visible cambiado a Z-UI, el comando `z-ui`, las referencias al repositorio apuntando al de Z-UI y sin los pasos de xray y fail2ban. Las preguntas, su orden, las opciones y el resumen final son los mismos.
- **Releases:** el *workflow* `release.yml` de 3x-ui, adaptado, publica `z-ui-linux-<arch>.tar.gz` (+ `.sha256`) con la misma estructura que espera el instalador.
- **Z-LK:** `.plugins download <url del .jar en la Release>` y reiniciar ZenithProxy (solo en el canal `java`).
