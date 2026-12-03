# Informe de análisis — ZenithProxy, activeHours, la cola de 2b2t y la API de 2b2t.vc

Fecha del análisis: 2 de diciembre de 2026.
Código analizado:

| Repositorio | Rama / commit | Fecha del commit |
|---|---|---|
| `rfresh2/ZenithProxy` | `1.21.4` @ `9394c9e35` | 2026-12-01 |
| `rfresh2/ZenithProxyExamplePlugin` | `1.21.4` @ `2e073b9` | 2026-11-16 |
| `rfresh2/ZenithProxyWebAPI` | `mainline` @ `62d8d79` | 2026-10-15 |
| `rfresh2/ZenithProxyChatControl` | `mainline` @ `b37f11d` | 2026-10-14 |
| `rfresh2/2b2t.vc-api` y `rfresh2/2b2t.vc-discord` | `mainline` (leídos en GitHub) | — |
| API en vivo `https://api.2b2t.vc` (OpenAPI en `/v3/api-docs`) | consultada el 2026-12-02 ~22:46 UTC | — |

Las rutas de archivo citadas son relativas a `ZenithProxy/src/main/java/com/zenith/`.

---

## 0. Resumen para quien tiene prisa

1. **activeHours no mira la posición de tu cuenta en la cola.** Calcula la ETA con la **longitud total de la cola regular** (la ETA que tendría una cuenta que entra *ahora* al final) y, si `ahora + esa ETA` cae dentro de ±5 min (±15 min si la ETA pasa de 8 h) de una hora registrada (16:00), **desconecta la cuenta aunque esté en la posición 3** y la vuelve a meter al final de la cola un minuto después. Lo único que la protege es que la sesión actual la haya iniciado el propio activeHours (`fullSessionUntilNextDisconnect`), que haya un jugador conectado al proxy (`whilePlayerConnected off`), que la cuenta tenga prioridad, o el enfriamiento de 1 hora. Por eso "a veces" te tira colas casi terminadas: ocurre con las colas que **no** empezó activeHours (las que vienen de la expulsión de las 8 h, de una reconexión automática, de un reinicio de ZenithProxy o de una actualización).
2. **Con ETAs mayores de ~40 h, activeHours con Queue ETA Calc no se dispara nunca** (solo evalúa la hora de hoy y la de mañana). Con ETA calc desactivado se dispara exactamente a las 16:00 todos los días. Ninguna de las dos combinaciones puede alcanzar tu objetivo de "máximo tiempo de juego".
3. **La ETA sale de una fórmula de 2b2t.vc:** `ETA (s) = 199 × posición^pow`. `factor = 199` es fijo; `pow` se reajusta cada 6 h con las esperas reales (≥ 3 h, sin prioridad) de los últimos 7 días que registra la flota de bots de rfresh2. Hoy `pow = 1.0241`, y con él la posición 469 da **30:00:xx**, que es justo el estado de Discord de tu ejemplo. La ETA depende **solo de la posición**; no usa cuánta gente está jugando, ni la hora del día, ni la cola prioritaria.
4. **ZenithProxy sí usa la API de 2b2t.vc**: para la ecuación de la ETA (`/queue/eta-equation`, cada hora), como respaldo de la longitud de la cola (`/queue`) y para el límite de sesión (`/limits/session-time-limit`). La longitud de la cola la obtiene primero con un *ping* de servidor de Minecraft a `2b2t.org`.
5. **Una cuenta con prioridad no tiene el límite de 8 h** (confirmado en el código y en la API), **pero sí puede pasar por una cola: la prioritaria**, que suele ser muy corta. betterWaking no tiene nada que administrar en ella.
6. **El promedio de cuentas en línea a la vez está fijado por la cola:** cada cuenta sin prioridad pasa `8 / (8 + ETA)` de su tiempo jugando. Ningún horario puede subir ese promedio; cualquier desconexión voluntaria lo baja. Lo único que un algoritmo puede decidir es **cuándo** juega cada una, y debe hacerlo gastando el menor tiempo posible. Esta es la idea central de betterWaking (ver el documento de arquitectura).

---

## 1. El módulo activeHours

Archivos: `module/impl/ActiveHours.java`, `command/impl/ActiveHoursCommand.java`, configuración en `util/config/Config.java` (líneas 566-573).

### 1.1 Opciones y valores por defecto

| Comando de Discord | Campo de configuración | Defecto | Qué hace realmente |
|---|---|---|---|
| `.activeHours on/off` | `activeHours.enabled` | `false` | Activa el temporizador de 1 minuto. |
| `.activeHours timezone <id>` | `timeZoneId` | `Universal` | Zona en la que se interpretan las horas. |
| `.activeHours add/del <hh:mm>` | `activeTimes` | vacío | Horas a las que se quiere **estar entrando al juego**. |
| `.activeHours queueEtaCalc on/off` | `queueEtaCalc` | `true` | Si está activo, se conecta en `hora − ETA`; si no, exactamente a la hora. |
| `.activeHours whilePlayerConnected on/off` | `forceReconnect` (nombre interno antiguo) | `false` | Si está en `off`, no actúa mientras haya un jugador controlando el proxy. |
| `.activeHours fullSessionUntilNextDisconnect on/off` | `fullSessionUntilNextDisconnect` | `true` | Protege la sesión **solo si la inició activeHours**, hasta la siguiente desconexión. |

### 1.2 El algoritmo exacto (cada minuto)

`handleActiveHoursTick()` se ejecuta cada minuto (`scheduleAtFixedRate(..., 0, 1, MINUTES)`) y evalúa, en este orden:

1. **Protección de sesión propia:** si `fullSessionUntilNextDisconnect` está activo **y** `activeSession == true` **y** el proxy está conectado → no hace nada. `activeSession` solo se pone en `true` cuando activeHours fue quien conectó (70 s después de reconectar en 2b2t, o justo después de conectar si estaba desconectado) y **se vuelve `false` con cualquier desconexión** (`onDisconnect`) y al activar o reiniciar el módulo (`onEnable`).
2. **Prioridad:** si está en 2b2t, la cuenta tiene prioridad y está conectada → no hace nada.
3. **Jugador conectado:** si hay un jugador conectado al proxy y `whilePlayerConnected` está en `off` → no hace nada.
4. **Enfriamiento:** si activeHours se disparó hace menos de 1 hora → no hace nada.
5. **Cálculo de la espera:** `queueLength` = longitud **total** de la cola regular (o de la prioritaria si la cuenta tiene prioridad), tomada de `Queue.getQueueStatus()`. Con `queueEtaCalc` activo, `espera = Queue.getQueueWait(queueLength)` = `199 × queueLength^pow` segundos; si no, `espera = 0`. **No se usa la posición de la cuenta.**
6. **Ventana:** para cada hora registrada `T`, se consideran `T de hoy` y `T de mañana` en la zona configurada. Si `ahora + espera` está dentro de `(T − r, T + r)`, con `r = 15 min` si la espera supera 8 h y `r = 5 min` en otro caso, **se dispara**.
7. **Disparo:** publica `ActiveHoursConnectEvent`, guarda la hora del disparo (para el enfriamiento) y:
   - si el proxy está conectado (**en cola o jugando, no distingue**): lo desconecta con el motivo `[Active Hours] Registered Time: 16:00`, cancela la reconexión automática para ese motivo (`onAutoReconnectDecision`) y programa una reconexión en **60 s** "para evitar el *queue skip* de reconexión de 2b2t";
   - si estaba desconectado: conecta de inmediato.

### 1.3 Por qué te tira colas casi terminadas

Combinando 1, 5 y 7: una cuenta conectada en la cola, cuya sesión **no** inició activeHours, se reinicia en cuanto `ahora + ETA(cola completa) ≈ 16:00`. La ETA de la cola completa (p. ej. 30 h) no tiene nada que ver con lo que le falta a esa cuenta (p. ej. 40 min).

Casos concretos en los que `activeSession` es `false` y la cola queda desprotegida:

| Cómo entró la cuenta a la cola | ¿Protegida? |
|---|---|
| activeHours la conectó (y no hubo ninguna desconexión desde entonces) | Sí |
| Expulsión por las 8 h → reconexión automática (5 s) → al final de la cola | **No** |
| Corte de red / *Read timed out* / kick → reconexión automática | **No** |
| Reinicio o actualización de ZenithProxy, reinicio de la instancia EC2 | **No** (`onEnable` pone `activeSession = false`) |
| Reinicio de 2b2t → reconexión | **No** |
| Activaste o desactivaste el módulo | **No** |

Ejemplo con tu configuración actual (16:00, Queue ETA Calc activado, ETA de la cola completa ≈ 30 h): una cuenta es expulsada por las 8 h a las 02:00, se reconecta sola y entra al final. A las 10:00 de ese mismo día se cumple `10:00 + 30 h = 16:00 de mañana`, y activeHours la reinicia, aunque lleve 8 h en cola. Si la ETA real de esa cuenta era menor (porque la cola avanzó más rápido o porque el dato de la cola tenía 5 min de antigüedad), la cuenta podía estar a menos de una hora de entrar: es exactamente lo que observaste.

### 1.4 Dos limitaciones adicionales que explican "casi no se conectaban"

- **Zona muerta con ETAs largas.** Como solo se evalúan `T de hoy` y `T de mañana`, la mayor espera que puede disparar algo es `(mañana a las T) − ahora`, que como mucho vale `24 h + T` (40 h si `T = 16:00`, medido a las 00:00). Con ETAs de 50, 70 o 90 h **activeHours con Queue ETA Calc nunca se dispara**, y con ETAs entre 24 y 40 h solo se dispara en una franja de la madrugada. Con varias horas escalonadas pasa lo mismo para cada una.
- **ETA de respaldo muy optimista.** Si ZenithProxy no logra descargar la ecuación (`dynamicQueueEtaEquation` desactivado o la API falla), usa `factor 199, pow 0.840`. Para una cola de 592 eso da **11,8 h**, cuando la ecuación actual da **38,2 h**: los disparos llegarían un día y medio tarde.

### 1.5 Ciclo natural sin activeHours

Si activeHours está apagado y la reconexión automática encendida (defecto: `autoReconnect on`, 5 s), cada cuenta sin prioridad hace: cola (W) → juega 8 h → expulsión → 5 s → cola (W) → … Su fracción de tiempo en el juego es `8 / (8 + W)`:

| ETA de la cola (W) | Tiempo jugando | Promedio de cuentas en línea a la vez (de 17) |
|---|---|---|
| 20 h | 28,6 % | 4,9 |
| 30 h | 21,1 % | 3,6 |
| 50 h | 13,8 % | 2,3 |
| 90 h | 8,2 % | 1,4 |

Eso es **el máximo posible**: en ese ciclo nunca hay un minuto desperdiciado. Cualquier desconexión voluntaria (de activeHours o de quien sea) solo agrega tiempo muerto. Un horario no puede aumentar el promedio de cuentas en línea, solo **moverlas** en el tiempo (juntarlas o repartirlas).

### 1.6 Qué puedes lograr con activeHours tal como está

| Objetivo | Configuración | Costo |
|---|---|---|
| **Máximo tiempo de juego por cuenta** (tu objetivo principal) | `activeHours off`, `autoReconnect on` | Ninguno. No controlas a qué hora juega cada una. |
| Estar jugando "alrededor" de una hora | `activeHours on`, `queueEtaCalc on`, `fullSessionUntilNextDisconnect on`, `whilePlayerConnected off`, **una sola hora** | Hasta una cola entera tirada por cuenta y por día; no funciona si la ETA supera ~40 h. |
| Conectar a una hora exacta | `queueEtaCalc off` | Entrarás al juego `W` horas después de esa hora; colas desprotegidas reiniciadas cada día a esa hora. |

No existe ninguna opción para "no reiniciar si faltan menos de X minutos" ni para usar la posición propia. **Recomendación mientras no uses betterWaking: `activeHours off` en todas las cuentas sin prioridad.** Si necesitas varias cuentas juntas para una granja, es preferible hacerlo a mano una vez y dejarlas ciclar.

---

## 2. Cómo detecta ZenithProxy la cola, la posición y la ETA

### 2.1 Longitud de las colas (prioritaria y regular)

`feature/queue/Queue.java`:

1. **Ping de servidor (método principal):** cada minuto se revisa si pasaron `queueStatusRefreshMinutes` (defecto **5 min**); si es así, hace un ping de lista de servidores a `2b2t.org:25565` y lee la "muestra de jugadores" que 2b2t pone en el ping: la línea 2 contiene `Queue: N` y la línea 3 `Priority: N`.
2. **Respaldo:** si el ping falla, `GET https://api.2b2t.vc/queue` (como mucho cada 5 min).
3. También se refresca al conectar a 2b2t.

### 2.2 Posición propia y estado

- **En cola / fuera de cola:** el encabezado del *tablist* contiene `2b2t is full`, `pending` o `in queue` (`TabListDataHandler.parse2bQueueState`). Al aparecer → `QueueStartEvent`; al desaparecer → `QueueCompleteEvent`; después → `ClientOnlineEvent` (en el juego).
- **Posición:** viene del subtítulo que 2b2t muestra en la cola (`Position in queue: N`) → `QueuePositionUpdateEvent` (`SetSubtitleTextHandler`).
- **Reinicio del servidor principal:** el texto de la barra de acción con "restart" → `ServerRestartingEvent`. Si el servidor principal se reinicia, 2b2t devuelve a los jugadores a la cola ("Kicked to queue") y los vuelve a meter (`QueueStartEvent(wasOnline=true)`).
- **Queue skip de reconexión:** el mensaje de chat dorado `Reconnecting to server 2b2t.` → `QueueSkipEvent`. ZenithProxy suma el tiempo de juego previo (`prevOnlineSeconds`) para que el contador de 8 h siga siendo correcto.

### 2.3 La ETA

`Queue.getQueueWait(pos) = factor × pos^pow` (segundos), con `factor` y `pow` descargados de `https://api.2b2t.vc/queue/eta-equation` cada 60 min (`dynamicQueueEtaEquation`, defecto `true`). Valores en vivo: `{"factor":199.0,"pow":1.0240708704019836}`.

En `queuePositionStr()` (el estado de Discord) se aplica a la **posición propia**; en activeHours, a la **longitud total**.

| Posición | ETA con `pow` actual (1,0241) | Con el respaldo de ZenithProxy (0,840) |
|---|---|---|
| 100 | 6,2 h | 2,7 h |
| 469 | **30,1 h** (tu ejemplo: 30:00:33) | 9,7 h |
| 592 | 38,2 h | 11,8 h |
| 1000 | 65,3 h | 18,3 h |

---

## 3. La API de 2b2t.vc y el comando `/queue` del bot

### 3.1 Qué es

`api.2b2t.vc` es una API pública de solo lectura (servidor en `rfresh2/2b2t.vc-api`, Java/Spring) alimentada por la flota de bots ZenithProxy de su autor desde 2022 ("más de 1 M de longitudes de cola y más de 20 k esperas de cola"). No requiere autenticación; algunos endpoints históricos tienen límite de peticiones (sin cifras publicadas) y sugieren usar los *feeds* SSE para datos en vivo. Especificación OpenAPI: `https://api.2b2t.vc/v3/api-docs`.

Endpoints relevantes para este proyecto:

| Endpoint | Devuelve | Uso en Z-UI |
|---|---|---|
| `GET /queue` | `{time, prio, regular}` (última medición) | Tarjeta "Cola de 2b2t" en Overview |
| `GET /queue/eta-equation` | `{factor, pow}` | ETA global y respaldo de la ETA de betterWaking |
| `GET /queue/month` | historial por minuto del último mes (~2,6 MB) | Opcional: gráfica histórica |
| `GET /limits/session-time-limit` | `{hours}` (hoy 8) | Duración de sesión que usa betterWaking |
| `GET /tablist/info` | jugadores en línea con `prio` y `bot` | Segunda fuente para detectar prioridad |
| `GET /players/priority` | cuentas que "probablemente" tienen prioridad (heurística diaria sobre 30 días) | Tercera fuente (débil) |
| `GET /playtime`, `/seen`, `/stats/player`, `/connections` | historial por jugador | Ficha de la proxy (opcional) |

### 3.2 De dónde sale la ETA (lado servidor)

`vc/service/QueueETAService.java` en `2b2t.vc-api`:

- `factor = 199.0`, **fijo** (no se ajusta).
- `pow` se recalcula **cada 6 h** con las filas de la tabla `queuewait` que cumplen: sin prioridad, inicio de cola en los **últimos 7 días** y espera **≥ 3 h**.
- Para cada espera registrada se calcula el exponente que la explica, `log(espera / 199) / log(longitud inicial de la cola)`, y `pow` es la **media recortada al 20 %** de esos exponentes.

### 3.3 El comando `/queue` del bot de Discord

`vc/commands/QueueCommand.java` en `2b2t.vc-discord`: llama a `GET /queue` y muestra tres campos: **Prio** (personas en la cola prioritaria), **Regular** (personas en la cola sin prioridad) y **ETA** = `factor × Regular^pow`, con formato `HH:MM:SS`. Es decir: **la espera estimada de una cuenta sin prioridad que entrara ahora al final de la cola**. Tu interpretación es correcta.

### 3.4 ¿De qué depende la duración real de la cola?

2b2t tiene un tope de jugadores en el servidor principal. Una persona de la cola entra cuando se libera un lugar, y **la cola prioritaria se atiende siempre antes que la regular**. Entonces la velocidad a la que avanza la cola regular es aproximadamente:

`(jugadores que salen del servidor por hora) − (cuentas con prioridad que entran por hora)`

- **Cuánta gente hay en la cola** determina tu posición al entrar (y por eso la ETA del bot sube y baja con ella).
- **Cuánta gente está jugando** importa solo a través de cuántos salen por hora (rotación): con el servidor lleno, cada salida es una entrada.
- **La cola prioritaria** frena a la regular.
- **Los reinicios y caídas** de 2b2t detienen la cola y reordenan a la gente.
- **La hora del día y el día de la semana** cambian la rotación y la llegada de gente con prioridad.

La fórmula de la ETA solo modela el primer punto. Con `pow ≈ 1` equivale a "≈ 199 s, unos 3,3 minutos por persona delante" (≈ 18 posiciones por hora), un promedio de 7 días.

### 3.5 ¿Qué tan confiable es?

- **Buena como orden de magnitud y para comparar días.** Cuando la cola está en 600, la espera de una cuenta nueva ronda las decenas de horas.
- **Mala para planear al minuto.** No ve la hora del día, los reinicios ni las oleadas de cuentas con prioridad. `pow` cambia cada 6 h, y un cambio pequeño mueve mucho la ETA: con 592 personas, `pow 1,024` da 38 h y `pow 0,87` da 14 h. Además, el valor que muestra ZenithProxy en el estado de Discord se basa en una longitud de cola que puede tener hasta 5 minutos de antigüedad.
- **El volumen de tu flota ayuda:** con 17 cuentas, varias suelen estar en la cola a la vez, y la velocidad real a la que baja su posición (posiciones por hora) es una medida directa y actual de la cola. Z-UI la usa para corregir la ETA (ver arquitectura, §6.3).

---

## 4. Cómo refleja ZenithProxy el estado en Discord

`discord/DiscordBot.java`:

| Elemento | Origen | Cuándo cambia |
|---|---|---|
| **Nombre** (`SrBig \| ZenithProxy`) | Apodo del bot en el servidor de Discord: `CONFIG.authentication.username + " \| ZenithProxy"` (`updateBotNickname`) | Al iniciar y en cada inicio de sesión de Minecraft, si `discord manageNickname on` |
| **Foto de perfil** | El ícono del servidor del proxy, que es la cabeza renderizada de la skin de la cuenta (`SkinRetriever.getRenderedAvatar`, PNG de 64×64), puesta con `setAvatar` | Al iniciar sesión, si `discord manageProfileImage on` y `server updateServerIcon on` |
| **Estado** (presencia) | `tickPresence()`, cada 15 s, si `discord managePresence on` | Ver tabla siguiente |

| Situación | Punto de color | Texto del estado |
|---|---|---|
| Reconexión automática en curso | Ausente (amarillo) | `AutoReconnecting...` |
| En la cola | Ausente (amarillo) | `posición / total - ETA: hh:mm:ss` (p. ej. `469 / 592 - ETA: 30:00:33`); `total` es la longitud de la cola regular, o de la prioritaria si la cuenta tiene prioridad |
| En el juego | En línea (verde) | `2b2t [hh:mm:ss]` (tiempo de juego, incluyendo *queue skips*) |
| Desconectado | No molestar (rojo) | `Disconnected` |
| Actualización disponible | según el estado | `Update Available: x.y.z` (25 % de las veces, si hay auto-update) |

El plugin Z-LK lee estos datos directamente de la instancia JDA de ZenithProxy (`DISCORD.jda()`: apodo efectivo, URL del avatar, actividad y estado) cuando el bot de Discord está activo, y si no lo está, reproduce la misma lógica, así que **el panel muestra exactamente lo que ves en Discord** aunque el bot esté apagado.

---

## 5. Prioridad: cómo saberlo de forma confiable

| Fuente | Cómo funciona | Confiabilidad |
|---|---|---|
| **Pie del tablist en la cola** (`TabListDataHandler.parse2bPrioQueueState`) | "This account has priority status…" → prioridad; "You can purchase priority queue…" → sin prioridad | **Alta**, pero solo se ve cuando la cuenta pasa por una cola |
| Entró al juego sin cola (`handlePlayerOnlineEvent`) | Si aún no se sabía, se asume prioridad | Media: solo la primera vez desde que arrancó el proceso |
| `CONFIG.authentication.prio` | Guarda el último valor; `PrioStatusUpdateEvent` cuando cambia | Persistente entre reinicios |
| API: `/tablist/info` (`prio` por jugador en línea) y `/players/priority` | Heurísticas de 2b2t.vc (sesiones de más de 8 h o reconexiones rápidas) | Complementaria |

Z-LK informa `Proxy.isPrio()` y el evento `PrioStatusUpdateEvent` al panel; el panel lo contrasta con `/tablist/info` y ofrece un **interruptor manual** (Automático / Forzar prioridad / Forzar sin prioridad) por si la detección se equivoca (por ejemplo, una prioridad recién comprada que aún no se ha visto en una cola). La prioridad de 2b2t es una suscripción, así que puede caducar: el panel actualiza el dato en cada cambio.

**Confirmado:** una cuenta con prioridad no tiene límite de sesión (`SessionTimeLimit` sale si `isPrio()`; la API documenta el límite "para jugadores sin prioridad"). **Matiz:** sí pasa por la cola **prioritaria** si el servidor está lleno (el estado de Discord muestra `pos / total_prio`), normalmente unos minutos. No cambia nada para betterWaking: las cuentas con prioridad se excluyen siempre.

---

## 6. Qué pasa en cada tipo de desconexión (código de ZenithProxy)

Base: `module/impl/AutoReconnect.java` (defecto `on`, `delaySeconds = 5`, más hasta 1 s de *jitter*). No reconecta si el motivo es: `Manual Disconnect`, `System Disconnect`, `Server closed.`, `Login Failed`, `Cannot join online mode server with offline auth` o `Max Playtime Disconnect`, ni si otro módulo cancela la decisión (activeHours lo hace con sus propias desconexiones).

**Queue skip de reconexión de 2b2t.** El código deja ver un comportamiento del servidor que no está documentado en la wiki: si una cuenta que estaba **en el juego** se desconecta y vuelve en poco tiempo, 2b2t la deja pasar sin hacer la cola y conserva su contador de sesión (`Reconnecting to server 2b2t.`). activeHours espera **60 s** precisamente para *evitar* ese salto, y el auto-updater supone que una reconexión rápida **durante la cola** conserva la posición ("most likely we queue skip reconnected while queueing"). La duración exacta de esa ventana no está publicada; el código usa 60 s como margen seguro. Conclusión práctica: **una reconexión en segundos casi nunca hace perder nada; una desconexión de más de un minuto sí manda a la cuenta al final de la cola.**

| Situación | Motivo / evento | Qué hace ZenithProxy | ¿Conserva el lugar? |
|---|---|---|---|
| Corte de red de la instancia, problema de AWS | `Read timed out.` (60 s sin paquetes) u otro error de red | Reconecta a los 5 s | Si estaba jugando: normalmente vuelve con queue skip. En la cola: probablemente sí, si la red vuelve rápido. Si la red tarda en volver, la reconexión falla. |
| La red sigue caída al reconectar | El inicio de sesión de Microsoft falla → `Login Failed` | **Deja de reintentar** (`Login Failed` no es reconectable) | No: la cuenta queda desconectada hasta que alguien la conecte. Z-UI lo detecta y la conecta. |
| Reinicio del servidor principal de 2b2t | Barra de acción "restart" → `ServerRestartingEvent`; la cuenta es "Kicked to queue" | Sigue conectada; vuelve a entrar con queue skip | Sí (se mantiene el contador de sesión) |
| Caída o reinicio del proxy de 2b2t | Desconexión (`Server restarting`, etc.) | Reconecta a los 5 s | No: todos hacen la cola de nuevo y el orden se mezcla |
| Kick por otros motivos | Mensaje del servidor | Reconecta a los 5 s | Igual que un corte de red |
| **Fin de las 8 h** | Kick de 2b2t con ~8 h de sesión (`onlineDurationWithQueueSkip` ≈ 8 h); aviso previo `SessionTimeLimitWarningEvent` | Reconecta a los 5 s | No: entra al final de la cola (ese es el ciclo normal) |
| Reinicio de ZenithProxy, actualización, reinicio de la instancia EC2 | `Server closed.` al apagar | Al arrancar se conecta solo si `autoConnect` está activo (defecto `false`) o si venía de una actualización automática con `shouldReconnectAfterAutoUpdate` | Si el proceso vuelve en menos de ~1 min, puede conservarlo; si no, no. **Con `autoConnect` desactivado, tras un reinicio de la instancia la cuenta se queda desconectada.** |
| Actualización automática | Solo se aplica tras una desconexión, si la cuenta no tiene prioridad está cerca del final de la cola (`total − pos ≤ 25`), o no está conectada | Reinicia el proceso | Diseñado para no tirar colas avanzadas |
| `.disconnect` | `Manual Disconnect` | No reconecta | — |
| activeHours | `[Active Hours] …` | Reconecta a los 60 s | No |

Estos casos son la base del diseño de betterWaking (documento de arquitectura, §7).

---

## 7. Plugins de ZenithProxy (lo necesario para Z-LK)

- **Solo funcionan en el canal `java`** (no en `linux`). Se instalan con `.plugins download <url>` o copiando el `.jar` a `plugins/`, y requieren reiniciar ZenithProxy (no hay recarga en caliente).
- **Plantilla:** `ZenithProxyExamplePlugin`, con Gradle 9.9.1, el plugin de Gradle `zenithproxy.plugin.dev` 1.2.+, compilado con Java 25 y con *bytecode* mínimo Java 21. La dependencia es `com.zenith:ZenithProxy:$mc-SNAPSHOT` (o una versión fija `3.x.y+$mc`). `gradle.properties` define `mc=1.21.4`.
- **API para plugins:** `registerConfig` (archivo JSON persistente en la carpeta de configuración de plugins), `registerModule`, `registerCommand`, `getLogger`. Todo lo de ZenithProxy (`Proxy`, `Globals.*`, eventos) es accesible.
- **Ejecutar comandos desde un plugin:** `CommandContext.create(línea, fuente)` + `COMMAND.execute(...)`; la salida es un `Embed` (título, descripción, campos, color) y líneas de texto. Es el mismo mecanismo que usan ZenithProxyWebAPI y ZenithProxyChatControl.
- **Listar comandos:** `COMMAND.getCommands()` devuelve cada comando con su `CommandUsage` (nombre, categoría, descripción, líneas de uso, alias), y `command.register()` devuelve su árbol de Brigadier (literales y argumentos con su tipo). Es la base de la adaptación automática del panel a nuevas versiones (arquitectura, §8).
- **El primer literal no distingue mayúsculas** (`downcaseFirstWord` + `CaseInsensitiveLiteralCommandNode`): `.zLK` y `.zlk` funcionan igual.
- **Versión más reciente** (releases de GitHub, 2 de diciembre de 2026): **`3.8.3+java.1.21.4.pre`** (pre-release del 1 de diciembre). La más reciente estable para 1.21.4 es `3.8.2+java.1.21.4`. Z-LK se compila contra `com.zenith:ZenithProxy:1.21.4-SNAPSHOT` (la última publicada para 1.21.4) y lo deja configurable en `gradle.properties` (`mc` y `zenith_version`). **Comprueba con `.status` que tus proxys están en el canal `java` y en 1.21.4.**

---

## 8. Conclusiones que guían el diseño

1. Mientras la ETA supere unas 16 h, un horario fijo diario no es compatible con "máximo tiempo de juego": el ciclo natural dura `W + 8 h`, que es más de un día.
2. El margen de mejora real no está en "conectar antes", sino en: (a) no tirar nunca colas avanzadas; (b) no dejar cuentas desconectadas sin motivo (`Login Failed`, `autoConnect` apagado, reinicios); (c) mover la fase de cada cuenta de la forma más barata posible, usando el momento natural de la expulsión de las 8 h, cuando la cuenta va a volver a la cola de todas formas.
3. La ETA de 2b2t.vc sirve como base, pero la velocidad observada en tu propia flota es más precisa.
4. La prioridad se detecta de forma fiable cuando la cuenta pasa por una cola; en otro caso, con heurísticas y un interruptor manual.
