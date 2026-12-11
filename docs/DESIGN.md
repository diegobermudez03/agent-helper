# Diseño del panel

Reglas de la interfaz de Agent Helper: el panel lateral (`extension/agent-helper/sidepanel/`) y el indicador de la página (`content/indicator.js`). Lee esto antes de tocar cualquiera de los dos. Escrito en TASK-062 a partir de la auditoría del 2026-12-05 ("Auditoría de la interfaz").

Estado: **aprobado por Juan Diego el 2026-12-08**, con los tres puntos que estaban por revisar tal como se proponían (nombre fuera de la cabecera, fuente del sistema, acento verde petróleo).

> **Nota del 2026-12-11 (ADR-0053).** El reenfoque cambia para quién y para qué es el panel: lo usa Juan Diego, que programa, y la conversación ya no pasa por aquí. Las secciones **1** (para quién), **2.3** (vistas), **2.6** (conversación) y **2.8** (primer uso) quedan superadas y se reescriben en TASK-092; el resto (sistema visual, componentes, textos, el botón nuevo del cuadro de texto del chat) sigue valiendo y lo comprueba `scripts/css-check.mjs`.

## 1. Para quién y para qué

- Quien usa el panel es una persona común con una cuenta de ChatGPT o Gemini, no alguien que programa (ADR-0043). No sabe qué es un `apply_patch`, una ruta absoluta ni un MCP, y no tiene por qué.
- En el panel la persona **opera una tarea**: pide algo, ve que avanza, decide cuando le toca (enviar, aprobar, elegir) y recibe el resultado. No es un panel de control para leer registros.
- El panel mide unos 360–480 px de ancho y comparte la pantalla con el chat del sitio. Cada línea de alto que no sea la conversación o una decisión pendiente se tiene que justificar.
- Orden de importancia en pantalla:
  1. Lo que espera a la persona ("te toca").
  2. La conversación: su pedido, lo que está pasando y el resultado.
  3. El cuadro para escribir.
  4. Todo lo demás (ajustes, conectores, historial), a un clic, fuera de la vista principal.

## 2. Estructura

### 2.1 Disposición

Panel de 400 × 900 con una tarjeta de aprobación abierta:

```
┌──────────────────────────────────────────┐
│ [Informe de ventas ▾] Agent Helper/Inf…  │  cabecera: 40 px, una línea
│ Chat  Historial  Conectores  Ajustes     │  vistas: 36 px
│ ● Envío automático activo · Ver detalle  │  línea de estado: 28 px, solo si hay algo
├──────────────────────────────────────────┤
│                                          │
│  (pedido de la persona)                  │
│  ▸ 3 pasos · 2 mensajes del chat         │  conversación: se desplaza
│  ● Esperando tu decisión                 │
│                                          │
├──────────────────────────────────────────┤
│ Te toca · 2                              │
│ Cambiar 2 archivos                       │  cola "te toca": pegada sobre
│ ▸ Ver cambios                            │  el cuadro, máx. 50 % del alto,
│ [ Aprobar y cambiar ]  [ Rechazar ]      │  se desplaza por dentro
├──────────────────────────────────────────┤
│ ┌─────────────────────────────┐ [📎][➤]  │  cuadro: 2 líneas, crece hasta 8
│ └─────────────────────────────┘          │
└──────────────────────────────────────────┘
```

(Los iconos del dibujo son marcadores; ver 3.7.)

Presupuesto de alto a 400 × 900: cabecera, vistas y línea de estado suman 104 px; el cuadro de texto, unos 96 px. La conversación y la cola "te toca" se quedan con ~700 px (78 %). El criterio de TASK-062 es al menos el 65 %, medido en la prueba E2E.

### 2.2 Cabecera (una línea)

- Un solo control con el nombre del chat y su carpeta abreviada (`Agent Helper/Informe…`, nunca la ruta absoluta). Al pulsarlo se abre el detalle del chat debajo de la cabecera, por encima de la conversación (no la empuja hacia abajo): renombrar, carpeta (elegir, escribir la ruta, volver a la propia), memoria, exportar. Se cierra con Escape, con el mismo control o al pulsar fuera.
- A la derecha, dos botones de icono: "Chats recientes" (abre la lista en el mismo lugar que el detalle) y "Chat nuevo".
- El estado de la página del sitio (hoy, la insignia `#page-badge`) deja de ser una insignia: si la página está lista no se dice nada; si no, pasa a la línea de estado (2.4).

El nombre del producto ya no aparece en la cabecera: Chrome lo muestra en la barra del panel lateral. Así la cabecera cabe en una línea.

### 2.3 Vistas

Chat, Historial, Conectores y Ajustes, como pestañas de texto. Ajustes reúne lo que hoy está en el pie:

| Sección de Ajustes | Contenido (hoy) |
|---|---|
| Permisos | Modo de este chat y el de siempre, comandos permitidos y archivos de fuera de la carpeta que el chat puede leer (`#perm-settings`, `#global-settings`, `#trust-rules`, `#chat-files`) |
| Envío | Modo de envío del sitio, intervalo, plan de pago (`#send-settings`) |
| Datos | Avisos de datos de cada sitio (`#help-data`) |
| Entorno | Python, Node.js (`#pyenv-box`, `#nodeenv-box`) |
| Vista | "Mostrar detalle técnico": los pasos con herramienta, argumentos y resultado (`#view-box`, TASK-064) |
| Idioma | `#language-box` |
| Licencia | Vacía hasta TASK-078 |
| Ayuda | Texto de ayuda, versiones, informe para soporte, diagnóstico, importar un chat (`#help`) |

Cada sección es un bloque con título (no un `<details>` dentro de otro). La vista Ajustes se desplaza entera; las secciones no se pliegan.

### 2.4 Línea de estado

Una sola línea entre las vistas y la conversación, con un punto de color, un texto de menos de ~8 palabras y "Ver detalle". Sustituye a `#send-notice`, `#perm-notice`, `#offline`, `#version-notice` y a la insignia de la página.

- Si hay varios estados, se muestra el de mayor prioridad y "+N": sin conexión con el motor > versión desfasada > el sitio rechazó el envío > Sin preguntar activo > envío automático activo > la página no está lista.
- "Ver detalle" abre el texto completo debajo de la línea (o la sección de Ajustes que corresponda, si el detalle es un ajuste). Los textos siguen la sección 10.
- El color del punto: aviso (`--warn`) para riesgo (automático, Sin preguntar, rechazo), error (`--bad`) para sin conexión, neutro (`--muted`) para información (página cargando).

### 2.5 Cola "te toca"

Todo lo que espera una decisión de la persona va en **un solo lugar**, pegado sobre el cuadro de texto, con la misma forma. La conversación se desplaza por detrás; la cola no.

Qué entra (hoy repartido entre `#status` y las tarjetas dentro de la conversación):

- Enviar el mensaje al chat (aprobar y enviar), la cuenta atrás del envío automático con Detener, Continuar, Insertar, Reintentar.
- Aprobar o rechazar una acción, o un paso entero ("Aprobar todo").
- Conectar un conector que propuso la IA.
- "¿Se ejecutó?" tras una caída del motor.
- Confirmar una memoria más corta.
- Seguir en otra conversación o en otro chat (límite, conversación llena, errores de formato).
- Aceptar el aviso de datos de un sitio que no se aceptó en el primer uso (otro sitio, o la guía se saltó).

Forma común de una tarjeta de la cola:

```
Te toca · 2                        ← el número, solo si hay más de una
<Qué pasa al pulsar, en una línea>  ← título: "Enviar el mensaje 3 al chat"
<Detalle plegado o corto>           ← diff, comando, texto del mensaje
<Aviso de riesgo, si lo hay>
[ Acción principal con verbo ]  [ Secundaria ]
<estado o error de la orden>
```

- El botón principal dice qué pasa: "Enviar al chat", "Aprobar y cambiar 2 archivos", "Ejecutar el comando", nunca "Aceptar" u "OK".
- Una sola acción principal por tarjeta. Rechazar, Detener y Cancelar son secundarios.
- Lo que la conversación ya muestra no se repite: el comando no aparece en la línea del paso y otra vez en la tarjeta (va en la tarjeta mientras espera, en el paso cuando ya se decidió).
- La cola ocupa como mucho el 50 % del alto del panel y se desplaza por dentro. Si hay varias tarjetas van una debajo de otra, en el orden en que hay que decidirlas, y la cabecera dice cuántas son.
- Un botón secundario suelto (Detener, Seguir en una conversación nueva) sin nada que decidir va como fila simple, sin tarjeta ni "Te toca".
- "Cancelar la tarea" no es de la cola: vive en la línea "trabajando" de la conversación como acción secundaria, para que esté también cuando no hay nada pendiente.

### 2.6 Conversación

- Cada tarea: el pedido de la persona (burbuja, a la derecha), los pasos plegados en una línea ("3 pasos · 2 mensajes del chat"), la línea "trabajando" mientras corre y la respuesta final (burbuja, a la izquierda, con formato de `markdown.js`).
- Deshacer, procesos en marcha y memoria guardada siguen al final de su tarea, en tamaño pequeño.
- Pasos en lenguaje llano (TASK-064): cada acción es una frase de la tabla `STEP_TEXT` de `panel.js` ("Leyó 3 archivos", "Quiere crear informe.md", "Ejecutó un programa (terminó bien)"); la herramienta, sus argumentos y el resultado técnico van plegados en la frase. Una herramienta sin entrada muestra su nombre. Mientras la tarea corre, el resumen plegado dice lo último que pasó y cuántos mensajes lleva. Con "Mostrar detalle técnico" (Ajustes → Vista) los pasos se ven como antes, en monoespaciada.
- Archivos de esta tarea (TASK-064): al terminar, una tarjeta con lo que la tarea creó o cambió (también lo que generó un comando en su carpeta), cada uno con "Abrir <nombre>" y "Mostrar en la carpeta". Va después de la respuesta final y antes de "Deshacer".
- Tarjetas de aprobación (TASK-064): primero una frase con lo que va a pasar (`[name=what]`: "Crear un archivo nuevo: notes.txt, 1 línea"), después el cambio o el comando. Si el comando nombra un archivo de salida (tras `>`, `-o`, `--output` o en un `.save("…")`), lo dice (`[name=will-create]`).
- Estado vacío: qué hace el producto en una frase y el primer paso, y debajo "Por ejemplo:" con tres pedidos que se pueden pulsar (TASK-061). Pulsar uno lo escribe en el cuadro, no lo envía. Son distintos si la carpeta del chat está vacía (o el chat aún no existe), tiene documentos o es un proyecto de programación (`chats.folder_kind`). No salen en una conversación que la persona ya empezó a mano.

### 2.7 Pie

Solo el cuadro de texto, adjuntar (icono) y enviar (icono con nombre accesible). Debajo, en una línea pequeña y solo cuando aplica: por qué no se puede enviar (`#send-hint`), los adjuntos como fichas y los errores de envío.

El cupo de mensajes del chat no se muestra (ADR-0042: el producto no supone cupos). Si una tarea se acerca al límite, lo dice la página del sitio y llega como una tarjeta de la cola ("seguir en otra conversación").

### 2.8 Primer uso

Una vez por instalación (`chrome.storage.local.firstRun`), la guía ocupa el panel entero (`#view-firstrun`, sin cabecera, vistas ni cuadro de texto) hasta terminarla o saltarla. Se vuelve a ver desde Ajustes → Ayuda → "Ver la guía de inicio". Quien actualiza una extensión que ya usó no la ve.

```
Paso 2 de 3                               ← no en la bienvenida
Cómo se envían los mensajes               ← --text-xl
<una o dos frases>
( ) Manual / (•) Aprobar y enviar / ( ) Automático + su riesgo
[ Usar Aprobar y enviar y seguir ]  [ Saltar la guía ]
```

Pasos: bienvenida (qué es y qué pasa en la pestaña, en dos frases), el aviso de datos del sitio (solo si no está aceptado), el modo de envío (D10: las tres opciones con su efecto, "Aprobar y enviar" marcada, el riesgo del automático siempre a la vista y, elegido, el aviso entero con el nombre del sitio) y la tarea de ejemplo ("Probar la tarea de ejemplo": el motor crea el chat "Práctica" con su carpeta y unas notas inventadas en el idioma de la interfaz, y la tarea empieza en el chat). Cada paso tiene una sola acción principal y "Saltar la guía" (en el último, "Terminar sin probar"). La línea de la prueba gratuita y el pago (TASK-078) va en la bienvenida.

## 3. Sistema visual

Todos los valores de esta sección son variables CSS en `panel.css` (`:root`). Fuera de los bloques de variables, `panel.css` no lleva colores, tamaños de letra ni radios escritos a mano: lo comprueba `scripts/css-check.mjs` (sección 6).

### 3.1 Tipografía

Familia: la del sistema (`system-ui, -apple-system, "Segoe UI", Roboto, sans-serif`); monoespaciada: `ui-monospace, "SF Mono", Menlo, Consolas, monospace`.

Motivo: el panel vive dentro de Chrome, junto a la interfaz del sistema; la fuente del sistema se lee bien en los cuatro idiomas a 12–14 px, no pesa nada y no exige incluir un archivo de fuente con su licencia (TASK-083). La identidad sale del color, el espaciado y el texto, no de la familia.

La alternativa es incluir una fuente propia (por ejemplo Inter o IBM Plex Sans, licencia OFL, ~100 KB por peso). Da más identidad, pero añade un aviso de terceros y peso a la extensión. Recomendación: sistema.

Escala (cuatro tamaños, dos pesos):

| Variable | Tamaño / interlineado | Uso |
|---|---|---|
| `--text-s` | 12 / 16 px | Metadatos, etiquetas de campo, código, pasos, ayudas bajo un control |
| `--text-m` | 14 / 20 px | Texto normal: burbujas, botones, campos, tarjetas |
| `--text-l` | 16 / 22 px | Títulos de tarjeta, nombre del chat, títulos de sección de Ajustes |
| `--text-xl` | 20 / 26 px | Solo el título del estado vacío y del primer uso |

- Pesos: `--weight-normal` 400 y `--weight-strong` 600. Nada de 300, 500 ni 700.
- Mínimo 12 px en todo, también en insignias, fichas y bloques de código.
- Los títulos del Markdown de la IA (`h1`–`h6`) se reducen a `--text-l` (h1–h3) y `--text-m` con peso fuerte (h4–h6): nunca más grandes que el título de una tarjeta.
- Nada de texto en mayúsculas con espaciado; nada de cursiva salvo citas.

### 3.2 Color

Neutros cálidos, un acento propio (verde petróleo) usado solo para la acción principal, el foco y el estado activo, y colores de estado reservados a su significado.

| Variable | Claro | Oscuro | Uso |
|---|---|---|---|
| `--bg` | `#ffffff` | `#1a1a19` | Fondo |
| `--surface` | `#f4f4f2` | `#242422` | Burbuja de la IA, fila al pasar el ratón, tarjeta de la cola |
| `--code` | `#efefec` | `#131312` | Código, diff, texto del mensaje pendiente |
| `--line` | `#e2e1dd` | `#353430` | Separadores (decorativos) |
| `--edge` | `#8c8a83` | `#77756e` | Borde de campos, casillas y botones secundarios (3:1) |
| `--fg` | `#1c1b19` | `#ecebe7` | Texto |
| `--muted` | `#5c5a54` | `#a9a7a0` | Texto secundario |
| `--accent` | `#0f6b66` | `#5cc4b8` | Botón principal, foco, pestaña activa, enlaces, punto "trabajando" |
| `--on-accent` | `#ffffff` | `#0c1514` | Texto sobre el acento |
| `--accent-soft` | `#e2f0ee` | `#1b3331` | Burbuja de la persona, opción elegida |
| `--ok` | `#1d7a3a` | `#5bc274` | Hecho, conectado |
| `--warn` / `--warn-bg` | `#8a4b00` / `#fcf0df` | `#f2b35c` / `#35290f` | **Solo riesgo**: automático, Sin preguntar, comando peligroso, contenido externo |
| `--bad` / `--bad-bg` | `#b42318` / `#fdecea` | `#ff8a80` / `#3d1a17` | Error, rechazo, sin conexión |
| `--add` / `--del` | `#e6f4ea` / `#fdecea` | `#12361f` / `#3d1714` | Líneas añadidas y quitadas de un diff |

Contrastes medidos (WCAG 2.1, sobre `--bg` salvo que se diga):

| Par | Claro | Oscuro |
|---|---|---|
| `--fg` | 17,2 | 14,6 |
| `--muted` (sobre `--bg` / `--surface` / `--code`) | 6,9 / 6,3 / 6,0 | 7,2 / 6,5 / 7,7 |
| `--accent` como texto | 6,3 | 8,3 |
| `--on-accent` sobre `--accent` | 6,3 | 8,9 |
| `--fg` sobre `--accent-soft` | 14,7 | 11,3 |
| `--edge` (no textual, mínimo 3) | 3,5 | 3,8 |
| `--warn` sobre `--warn-bg` | 6,1 | 7,7 |
| `--bad` sobre `--bad-bg` | 5,8 | 6,8 |
| `--ok` | 5,4 | 7,8 |

Reglas:

- El acento aparece en un solo botón por zona (el principal de la tarjeta de la cola, Enviar). Si hay dos botones de acento a la vista, uno sobra.
- El naranja de aviso significa riesgo. El cupo, la información y los consejos van en `--muted`.
- Ningún significado solo por color: cada punto de estado lleva texto, cada diff lleva `+`/`−`.
- Tema claro u oscuro según el sistema (`prefers-color-scheme`); `data-theme=light` en `<html>` fuerza el claro (lo usa la vista previa).

El acento verde petróleo sustituye al azul genérico (`#0b6bcb`). El verde de "hecho" (`--ok`) se distingue por tono y porque siempre va con texto. Si prefieres otro tono, solo cambian `--accent`, `--on-accent` y `--accent-soft` (y vuelvo a medir los contrastes).

### 3.3 Espaciado

Rejilla de 4 px: `--space-1` 4, `--space-2` 8, `--space-3` 12, `--space-4` 16, `--space-6` 24 px. Márgenes y rellenos solo con esos valores.

- Borde del panel a contenido: `--space-3`.
- Dentro de una tarjeta: `--space-3`; entre sus bloques, `--space-2`.
- Entre tareas de la conversación: `--space-4`.

### 3.4 Radios

`--radius-control` 6 px (botones, campos, código), `--radius-card` 10 px (tarjetas, burbujas, detalle del chat), `--radius-pill` 999 px (solo fichas de adjuntos y el indicador de la página).

### 3.5 Bordes y sombras

- Bordes de 1 px. Separadores con `--line`; controles con `--edge`.
- Una sola sombra, para lo que flota sobre la conversación (el detalle del chat, la cola "te toca" cuando la conversación se desplaza por detrás): `--shadow-float`, `0 -1px 0 var(--line), 0 -4px 12px rgb(0 0 0 / .08)`. Nada más lleva sombra.

### 3.6 Movimiento

- Transiciones de 120 ms para hover, foco y abrir o cerrar un detalle. Nada de rebotes ni deslizamientos largos.
- Lo único que se mueve en bucle es el punto de "trabajando" (`.live`) mientras la tarea corre de verdad. Se apaga con `prefers-reduced-motion`.

### 3.7 Iconos

- SVG en línea, 16 px, trazo de 1,5 px, `currentColor`, dibujados en `sidepanel/icons.js` (sin biblioteca externa ni archivos de terceros).
- Solo donde el texto no cabe y el significado es universal: enviar, adjuntar, chat nuevo, chats recientes, cerrar, desplegar. Todo lo demás es texto.
- Un botón de icono lleva `aria-label` y `title` con su nombre traducido.

## 4. Componentes y sus estados

Todo control interactivo mide al menos 28 px de alto (32 px los botones de la cola y del pie) y tiene estos estados:

| Estado | Cómo se ve |
|---|---|
| Reposo | Ver cada componente |
| Hover | Fondo `--surface` (secundarios) u oscurecer el acento con `color-mix` al 88 % (principal) |
| Foco (teclado) | Anillo de 2 px `--accent` con 2 px de separación (`:focus-visible`), en todo lo enfocable |
| Activo / elegido | Pestaña: texto `--fg` y borde inferior de 2 px `--accent`. Opción de radio: fondo `--accent-soft` |
| Desactivado | Opacidad 0,5 y cursor normal; el motivo se dice en una línea cercana (no solo en un `title`) |
| Cargando | El botón dice qué hace ("Enviando…") y queda desactivado; nada de spinners |
| Error | Texto `--bad` de `--text-s` debajo del control que falló, con el motivo traducido (`errText`) |
| Vacío | Una frase en `--muted` que dice qué aparecerá ahí y cómo llegar |

Componentes:

- **Botón principal**: fondo `--accent`, texto `--on-accent`, `--text-m` fuerte, radio de control, alto 32 px.
- **Botón secundario**: fondo `--bg`, borde `--edge`, texto `--fg`.
- **Botón de texto** (hoy `button.link`): texto `--accent`, sin borde, alto mínimo 28 px. Solo para acciones menores dentro de un bloque; si hay más de dos juntos, van en un menú.
- **Botón de icono**: 28 × 28 px, sin borde, `--muted`; hover `--surface`.
- **Campo y área de texto**: borde `--edge`, radio de control, `--text-m`, relleno `--space-2`.
- **Tarjeta**: fondo `--bg` (en la conversación) o `--surface` (en la cola), borde `--line`, radio de tarjeta, relleno `--space-3`. **Nunca una tarjeta dentro de otra**: un bloque dentro de una tarjeta es una sección con título, un `<details>` o un bloque de código.
- **Aviso de riesgo dentro de una tarjeta**: una línea con borde izquierdo de 3 px `--warn` y texto `--fg`; el fondo `--warn-bg` solo para el aviso de la línea de estado al desplegarse.
- **Burbujas**: persona, `--accent-soft`, alineada a la derecha; IA, `--surface`, a la izquierda. Radio de tarjeta.
- **Pasos**: `<details>` con una línea de resumen `--text-s` `--muted`; dentro, una lista con línea izquierda `--line`.
- **Ficha** (adjunto): `--text-s`, borde `--line`, radio píldora, con botón de quitar de 28 px de objetivo (con relleno invisible si hace falta).

## 5. Textos largos e idiomas

La interfaz va en inglés, español, portugués de Brasil y francés (ADR-0048). El francés y el portugués suelen ocupar un 20–30 % más que el inglés.

- Ningún contenedor de texto tiene ancho fijo en píxeles. Los botones se adaptan a su texto y una fila de botones pasa a la línea siguiente (`flex-wrap`) antes que cortar o encoger el texto.
- Un botón nunca corta su texto con puntos suspensivos. Si en francés no cabe en una línea a 360 px, el texto es demasiado largo y se acorta en el catálogo (TASK-063).
- Lo que sí se corta con puntos suspensivos, con el texto entero en `title`: el nombre del chat, la carpeta abreviada, la línea de estado y los nombres de archivos en fichas.
- Las pestañas caben en una línea a 360 px en los cuatro idiomas (en francés: "Chat", "Historique", "Connecteurs", "Paramètres"). Si no, se desplazan en horizontal, nunca pasan a dos líneas.
- Las capturas se revisan en español y en francés.
- Un aviso visible no pasa de 30 palabras; lo demás va detrás de "Ver detalle" (sección 10).

## 6. Accesibilidad y comprobaciones

- Contraste AA en los dos temas (tabla de 3.2): 4,5:1 para texto, 3:1 para bordes de controles y el anillo de foco.
- Foco visible en todo lo enfocable; el orden de tabulación sigue el visual: cabecera, vistas, línea de estado, conversación, cola, cuadro de texto.
- Al aparecer una tarjeta en la cola, el foco no salta; un lector de pantalla la anuncia (`aria-live="polite"` en la cola).
- Botones de icono con nombre accesible. Las pestañas con `role=tablist`/`tab` y `aria-selected`.
- Objetivos de al menos 28 px de alto.
- `scripts/css-check.mjs` falla si `panel.css` tiene, fuera de los bloques de variables: un color (`#…`, `rgb(`, `hsl(` o un nombre de color), un `font-size` o `border-radius` que no sea una variable, un `font-weight` que no sea una variable, o una variable de tamaño por debajo de 12 px.

## 7. Lo que no se hace

- Degradados, brillos, vidrio esmerilado, sombras salvo `--shadow-float`.
- Emojis como iconos; insignias decorativas (una insignia solo si dice un estado que cambia).
- Movimiento en bucle que no indique actividad real; animaciones de entrada.
- Tarjetas dentro de tarjetas.
- Texto en mayúsculas con espaciado entre letras; títulos más grandes que `--text-xl`.
- Texto por debajo de 12 px.
- Más de un botón de acento por zona; enlaces azules sueltos en fila (más de dos acciones de texto juntas van en un menú).
- Rutas absolutas, nombres de herramientas o identificadores internos como contenido principal (van plegados en el detalle; TASK-064).
- Repetir lo mismo en dos sitios (el comando en el paso y en la tarjeta, la guía del indicador dentro del panel).
- Usar el naranja de aviso para algo que no es un riesgo.
- Un framework, un paso de compilación o fuentes y bibliotecas descargadas de internet.

## 8. Pruebas

- `node scripts/css-check.mjs` comprueba `panel.css` (sección 6).
- En `scripts/extension-e2e.mjs`, el clic de prueba (`q.click`) hace lo que haría una persona para llegar a un control: si está en otra vista, pulsa su pestaña; si está dentro de un desplegable cerrado (el detalle del chat, la línea de estado, la memoria), lo abre. Las comprobaciones de texto leen el DOM aunque la vista esté oculta, salvo `innerText`, que solo ve lo visible.
- `q.shot(nombre, vista)` captura la vista Chat salvo que se pida otra, siempre en tema claro; con `E2E_DARK=1` guarda también `<nombre>-oscuro.png`.
- Con una aprobación abierta en un panel de 400 × 900, la prueba mide que conversación y cola ocupen al menos el 65 % del alto (escenario de la variante `a`).

## 9. El indicador de la página

`content/indicator.js` es una píldora en la página del sitio, sin botones. Usa los mismos colores (`--bg`, `--fg`, `--line`, `--accent`, `--bad`), `--text-s` y `--radius-pill`, copiados en su `:host` porque vive en otro documento; si cambian aquí, cambian ahí.

## 10. Textos y vocabulario

Escrito en TASK-063. Vale para el panel, el indicador de la página, la página de vuelta de los conectores, el instalador, `LEEME.txt` y los mensajes del motor que llegan a una persona. Los textos que ve la IA (protocolo) no entran aquí.

### 10.1 Una palabra por cosa

| Cosa | es | en | pt_BR | fr | Palabras descartadas |
|---|---|---|---|---|---|
| Quien responde en la pestaña y propone las acciones (ChatGPT, Gemini, DeepSeek) | la IA | the AI | a IA | l'IA | agente, asistente, modelo; "el chat" como actor ("el chat está respondiendo") |
| Quien hace las acciones en el equipo y escribe los mensajes | Agent Helper | Agent Helper | Agent Helper | Agent Helper | la extensión, el motor, primera persona ("no pude", "no reconozco") |
| La parte instalada en el equipo, cuando hay que distinguirla | el programa de Agent Helper | the Agent Helper program | o programa do Agent Helper | le programme Agent Helper | el motor, el host |
| La página de ChatGPT, Gemini o DeepSeek | el sitio (o su nombre) | the site | o site | le site | el chat ("inicia sesión en el chat", "el cuadro del chat") |
| La unidad del panel: nombre, carpeta, memoria, historial | chat | chat | chat | chat | proyecto |
| Una conversación del sitio (un chat puede tener varias) | conversación | conversation | conversa | conversation | — |
| Lo que la persona pide en un mensaje y todo hasta la respuesta final | tarea | task | tarefa | tâche | ciclo, ejecución |
| Una vuelta: un mensaje a la IA y su respuesta | paso | step | passo | étape | procesamiento, turno |
| Lo que Agent Helper escribe en el sitio para la IA | mensaje | message | mensagem | message | prompt |
| Algo que la IA pide hacer en el equipo (cambiar un archivo, un comando, un conector) | acción | action | ação | action | herramienta, llamada |
| Lo que ofrece un conector y la IA usa | función | function | função | fonction | herramienta (salvo en el formulario técnico del conector) |
| Un servicio o programa que se conecta para que la IA lo use | conector | connector | conector | connecteur | servidor MCP (solo en el detalle y el formulario a mano) |
| Donde trabaja la IA | la carpeta del chat | the chat folder | a pasta do chat | le dossier du chat | directorio, raíz |
| El ordenador de la persona | tu equipo | your computer | seu computador | votre ordinateur | máquina |

"Extensión", "motor" y "protocolo" solo aparecen donde la persona los ve con ese nombre: Ajustes → Ayuda → Versiones y las instrucciones de `chrome://extensions`.

### 10.2 Reglas

- **Avisos**: una frase con el efecto y, si la hay, la acción; como mucho 30 palabras visibles en los cuatro idiomas. El resto va detrás de "Ver detalle" (`moreDetail` en `panel.js`, claves `<clave>_detail`). El contenido legal del aviso de datos y de los modos con riesgo no se recorta: se reordena (primero qué pasa y cómo evitarlo; en el detalle, qué hace la empresa con los datos y cómo apagarlo).
- **Botones**: dicen lo que pasa al pulsarlos y sobre qué: "Enviar a ChatGPT", "Crear notes.txt", "Ejecutar el comando", "Borrar viejo.txt", "Activar el envío automático". Nunca "Aceptar", "OK" ni "Aprobar" a secas.
- **Errores**: qué pasó, por qué si se sabe, y el siguiente paso ("Recarga el panel", "reinicia Chrome"). Sin primera persona ("No se pudo…", no "No pude…") y sin códigos internos como texto principal.
- **Modos**: el nombre en negrita, debajo una línea con el efecto y, si tiene riesgo, una línea con borde de aviso. Sin la frase larga tras dos puntos.
- **Estilo**: frases cortas; sin signos de exclamación; sin mayúsculas de énfasis; títulos sin punto final; un número va con su comparación cuando la hay ("las últimas 20 de 45").

### 10.3 Comprobación

`node scripts/i18n-check.mjs` falla si un texto pasa de 30 palabras (salvo las claves `_detail` y el detalle legal de cada sitio, `data_<sitio>_use|off`) o usa una palabra descartada de 10.1 (salvo `ver_*`, `indicator_title`, `paid_label` y los ejemplos de configuración).
