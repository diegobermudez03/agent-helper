# Guion de las sesiones de validación (TASK-017)

Para Juan Diego, que hace las sesiones. Lo prepara Claude; los resultados los resume Claude a partir de las notas.

## Qué queremos saber

Pregunta central (ADR-0011): **¿una persona no técnica acepta pulsar enviar en cada paso, en una tarea real, o el clic por paso estorba tanto que hay que replantear el flujo?**

Preguntas secundarias:

1. ¿Entiende qué hace la extensión sin que se lo expliquen más que en una frase?
2. ¿Lee el mensaje antes de enviarlo o envía a ciegas? ¿Le importa no saber qué dice?
3. ¿Entiende la tarjeta de aprobación (el diff) y decide con criterio?
4. ¿Confía en dejar que el chat toque sus archivos?
5. ¿Qué tareas reales haría con esto? (Orienta F3: Word, Excel, PDF.)

No se evalúa la instalación: la hace Juan Diego antes de la sesión. El instalador para el público llega en F3.

## Participantes

- 3 a 5 personas que no programan y que usan ChatGPT al menos de vez en cuando. Mejor si varían en edad y en cuánto usan el computador. Idealmente no todas de la familia cercana: tienden a ser amables.
- Cada una con su propia cuenta de ChatGPT (la gratuita sirve). Si no tiene, la crea antes de la sesión, no durante.
- Un Mac con Google Chrome. Dos opciones:
  - **A. El Mac de la persona** (recomendada): Juan Diego instala el kit antes de empezar (10 minutos) y lo desinstala al final si la persona quiere.
  - **B. Un Mac personal de Juan Diego** con un perfil de Chrome nuevo para cada persona. Al terminar: cerrar sesión en ChatGPT, borrar ese perfil y correr `bash desinstalar.sh --borrar-datos` para que la siguiente persona no vea el historial de la anterior. **Nunca el portátil de Sezzle.**
- En persona es lo mejor. Por videollamada también sirve si la persona comparte pantalla y la instalación ya está hecha.

## Privacidad y consentimiento

Antes de empezar, decirle a la persona, con estas palabras o parecidas:

> "Lo que hagamos hoy pasa por tu cuenta de ChatGPT: el contenido de los archivos de la carpeta que elijas se manda a ChatGPT, igual que si los pegaras en el chat. Vamos a usar unos archivos de ejemplo que traje yo. Voy a tomar notas de lo que hagas y digas, sin tu nombre. ¿Te parece bien? Puedes parar cuando quieras."

- Solo archivos de práctica, salvo que la persona quiera probar con un archivo suyo de texto y entienda que va a ChatGPT.
- Las notas van sin nombre: P1, P2, P3… El repositorio es público: nada de nombres, correos, capturas con datos ni contenido de archivos personales.
- Grabar pantalla o audio solo con permiso explícito, y la grabación no va al repositorio.

## Antes de la primera sesión (Juan Diego, una vez)

1. Con el repositorio al día: `scripts/build-tester-kit.sh`. Deja `dist/agent-helper-kit-<versión>.zip`.
2. **Sesión 0, piloto contigo mismo**, en el Mac donde vayas a hacer las sesiones y con el kit, no con `register-host.sh`:
   - Si ese Mac es el tuyo de desarrollo: cierra el motor de desarrollo (`pkill -TERM -f "agentd serve"`). El kit reemplaza el registro del host; para volver al de desarrollo, corre otra vez `scripts/register-host.sh`. Los dos comparten la base de datos del motor.
   - Haz las tres tareas de abajo en chatgpt.com. Si el panel dice "No reconozco esta página", ChatGPT cambió su interfaz: copia el diagnóstico de la página (botón del panel) y pásaselo a Claude antes de hacer sesiones.
   - Anota cuánto tardaste y cuántas veces pulsaste enviar en cada tarea: es la referencia.
3. Ten a mano este guion impreso o en otra pantalla, y la [plantilla de notas](notas-plantilla.md).

## Antes de cada sesión

- Opción A: copia el .zip al Mac de la persona (USB, AirDrop o descarga), descomprímelo y corre en Terminal `bash <carpeta del kit>/instalar.sh`. Carga la extensión siguiendo lo que imprime el instalador.
- Opción B: perfil nuevo de Chrome, carga la extensión desde `~/AgentHelper/extension` y corre `bash instalar.sh --reiniciar-practica` para dejar los archivos de práctica limpios.
- La persona inicia sesión en chatgpt.com. Comprueba que el panel diga "Chat listo".
- No elijas la carpeta ni escribas nada en el panel: eso lo hace la persona. Tampoco abras el panel antes: la primera vez muestra la guía de primer uso (TASK-061), que es parte de la sesión. En la opción B, si el perfil ya la vio, vuelve a dejarla pendiente desde la consola del service worker de la extensión: `chrome.storage.local.remove('firstRun')`, y quita el aviso de datos aceptado (`chrome.storage.local.remove('sendPrefs')`).

## Guion (unos 45 minutos)

### 1. Bienvenida (3 min)

Leer en voz alta:

> "Gracias por ayudarme. Estoy probando un programa, no a ti: si algo no funciona o no se entiende, es culpa del programa y eso es justo lo que necesito saber. Mientras lo usas, intenta decir en voz alta lo que piensas: qué buscas, qué esperas que pase, qué te confunde. Yo no te voy a ayudar mucho, porque quiero ver cómo sería si estuvieras sola o solo en tu casa; si te quedas trabada o trabado más de un par de minutos, te doy una pista."

### 2. Preguntas iniciales (5 min)

1. ¿Para qué usas ChatGPT (u otro chat de IA)? ¿Cada cuánto?
2. ¿Alguna vez le has pasado un archivo o has copiado el texto de un documento para que te ayude con él? ¿Cómo te fue?
3. ¿Qué tipo de archivos manejas más en el computador: Word, Excel, PDF, notas, fotos…?

### 3. Explicación (1 min)

Solo esto, sin demostrar nada:

> "Esto es una extensión de Chrome. Con ella, ChatGPT puede leer y cambiar archivos de una carpeta que tú eliges. La extensión escribe los mensajes en el chat por ti, pero tú decides cuándo enviarlos, y antes de cambiar un archivo te muestra el cambio para que lo apruebes. Ese panel de arriba a la derecha es la extensión. La carpeta con la que vamos a trabajar se llama `AgentHelper/practica` y está en tu carpeta personal."

### 4. Tareas (25–30 min)

Dar cada tarea en voz alta o en un papel, con estas palabras, sin mencionar botones. Si la persona no sabe por dónde empezar después de 2 minutos, primera pista: "mira el panel". Segunda pista: decir el botón concreto. Anotar cada pista.

**Tarea 0. Primer uso (unos 5 min).**

> "Abre el panel de la extensión y sigue lo que te pida."

- Resultado esperado: la guía de primer uso, sin pistas: qué es (Empezar), el aviso de datos de ChatGPT (aceptar), cómo se envían los mensajes ("Aprobar y enviar" viene marcada; si elige el automático, anotar si leyó el riesgo) y "Probar la tarea de ejemplo". La tarea de ejemplo crea el chat "Práctica" con su carpeta en `~/Agent Helper/Práctica` y pide a la IA `pendientes.md` a partir de unas notas de reunión: la persona envía cada mensaje con "Enviar a ChatGPT" y aprueba crear el archivo.
- Anotar: si leyó o saltó la guía, si entendió qué modo de envío eligió (preguntar al final: "¿quién envía los mensajes ahora?"), si la tarea de ejemplo terminó y cuánto tardó.
- Si saltó la guía, no la reabras: sigue con la tarea 1 y anótalo.

**Tarea 1. Lista de pendientes (calentamiento).**

> "En la carpeta hay unas notas de una reunión de la junta de un conjunto. Pídele que haga un archivo nuevo con la lista de pendientes: qué hay que hacer, quién y para cuándo."

- Resultado esperado: un archivo nuevo (p. ej. `pendientes.md` o `.txt`) con unos 7 pendientes: recoger la cuota de diciembre (hasta el 15), plomero para la gotera (Marta, esta semana), novena del 16 (Lucía), pesebre (Camilo), avisos de los perros (Camilo), bombillo de la entrada (don Hernando, el sábado), propuesta de presupuesto (Marta, antes del 20), averiguar las cámaras (sin responsable).
- Pasos típicos: leer la carpeta, leer las notas, crear el archivo (una tarjeta de aprobación). Unos 3–4 envíos.
- Pantallas de TASK-064: mientras trabaja, el panel muestra una sola línea con lo que pasa ahora ("Leyó notas-junta.txt · 2 mensajes a la IA"); la tarjeta dice primero "Crear un archivo nuevo: pendientes.md, N líneas" y después el cambio; al terminar aparece "Archivos de esta tarea" con "Abrir pendientes.md" y "Mostrar en la carpeta". Al final de la tarea, sin pista: **"¿Dónde quedó la lista? Ábrela."** Anotar si la encuentra en el panel, si usa "Abrir" o la busca en el Finder, y cuánto tarda.

**Tarea 2. Corregir una carta (aprobar un cambio).**

> "Hay un borrador de una carta para la administración. Pídele que corrija la ortografía y que la deje más formal, sin cambiar lo que se pide."

- Resultado esperado: `carta-borrador.txt` editado. Errores a corregir, entre otros: "Administracion", "por que", "parquedero", "ves", "esta dañando", "a hecho". El reclamo (gotera, puesto 14, pedir una fecha) se mantiene.
- Lo importante aquí es la **tarjeta con el cambio**: ¿la lee?, ¿entiende qué es lo rojo y lo verde?, ¿aprueba sin mirar? Si rechaza, ¿sabe qué pasa después?

**Tarea 3. Gastos del mes (varios pasos).**

> "Hay un archivo con los gastos de noviembre. Pídele que le agregue a cada gasto una categoría (mercado, transporte, servicios, comida fuera, etc.) y que haga un resumen con cuánto se gastó en total y por categoría."

- Resultado esperado: el CSV con una columna nueva de categoría y un archivo de resumen. Valores de referencia: **22 gastos, total $2.731.100**. Mercado (Éxito y D1) $532.700. Gasolina $277.000. Arriendo, luz, agua e internet $1.439.500. Las demás categorías dependen de cómo agrupe el chat.
- Pantallas de TASK-064: si la IA genera el resumen con un programa, la tarjeta del comando puede decir "El comando nombra resumen.xlsx: puede crearlo o cambiarlo"; el archivo sale en "Archivos de esta tarea" como "lo creó o cambió un programa". Preguntar al terminar: **"¿Qué hizo la IA para llegar a esto?"** y anotar si abre la lista de pasos y si la entiende sin el detalle técnico.
- Es la tarea con más envíos: aquí se ve si el clic por paso cansa. **Anotar el total del resumen y si coincide con $2.731.100.** Un total equivocado es un hallazgo (los modelos suman mal).

**Tarea 4. Opcional, si sobra tiempo.** Una de estas:

- "La receta del ajiaco es para 4 personas. Pídele que la ajuste para 10."
- Con un archivo de texto propio, si la persona quiere y entiende que va a ChatGPT. Si está en Documentos o Escritorio, macOS puede preguntar si Chrome puede acceder a esa carpeta: es esperado, y anotar cómo reacciona la persona.

### 5. Preguntas finales (8 min)

Después de cada tarea, una sola pregunta rápida: **"Del 1 al 7, ¿qué tan fácil fue? (1 muy difícil, 7 muy fácil)"**.

Al final:

1. ¿Qué te pareció tener que pulsar enviar en cada mensaje? (Dejar que conteste libre; después, si no lo dijo: ¿molesto, normal, te dio tranquilidad?)
2. ¿Leíste los mensajes que la extensión escribía antes de enviarlos? ¿Por qué sí o por qué no?
3. Si la extensión los enviara sola, sin que pulsaras nada, ¿te sentirías más tranquila o tranquilo, igual, o menos? ¿Por qué?
4. Cuando apareció el cambio para aprobar, ¿entendiste qué ibas a aprobar? ¿Te bastó la frase de arriba o miraste el cambio? Al terminar, ¿supiste dónde quedó lo que hizo? ¿Para qué te sirvió la lista de pasos?
5. ¿Dejarías que hiciera esto con tus archivos de verdad? ¿Con cuáles no?
6. ¿Para qué lo usarías tú, en tu vida o tu trabajo? ¿Con qué tipo de archivos?
7. ¿Qué fue lo más confuso? ¿Qué cambiarías primero?
8. Del 0 al 10, ¿qué tan probable es que se lo recomiendes a alguien que conoces?

### 6. Cierre (2 min)

Agradecer. Opción A: preguntar si quiere que se desinstale (`bash desinstalar.sh --borrar-datos` y quitar la extensión en `chrome://extensions`). Opción B: cerrar sesión en ChatGPT, borrar el perfil de Chrome y `bash desinstalar.sh --borrar-datos`.

## Qué observar durante las tareas

Anotar en la [plantilla](notas-plantilla.md), con la hora cuando se pueda:

- **Envíos**: cuántas veces pulsó enviar en cada tarea. Compararlo con la sesión 0.
- **Lectura**: ¿mira el mensaje antes de enviar, o envía en cuanto aparece? ¿Comenta algo del texto (en inglés, JSON, largo)?
- **Espera**: ¿sabe cuándo le toca? ¿Mira el panel o el chat? ¿Envía antes de tiempo o se queda esperando sin saber que debe enviar?
- **Por su cuenta**: ¿escribe en el chat directamente, borra el mensaje de la extensión o lo edita?
- **Tarjeta de aprobación**: tiempo mirándola, si la entiende, qué decide. ¿Lee la frase de arriba ("Crear un archivo nuevo…") y se salta el cambio, o mira el cambio?
- **Pasos y archivos** (TASK-064): ¿entiende la línea de lo que pasa ahora? ¿abre la lista de pasos? ¿alguna frase de los pasos la confunde (anotar cuál)? ¿encuentra lo que produjo la tarea en "Archivos de esta tarea" y usa "Abrir"? ¿Alguien activa "Mostrar detalle técnico" en Ajustes → Vista?
- **Confusión**: momentos de duda, frases textuales ("¿y ahora?", "¿ya está?"), dónde busca.
- **Pistas**: cuántas, cuáles y en qué momento.
- **Fallos del producto**: panel "No reconozco esta página", límite de mensajes de la cuenta gratuita, el chat responde algo que la extensión no entiende, errores. Si hay un fallo, botón "Copiar diagnóstico de la página" del panel y guardarlo para Claude.
- **Resultado**: ¿la tarea quedó bien hecha? (comparar con lo esperado de arriba).
- **Emoción**: aburrimiento, desconfianza, sorpresa, entusiasmo.

## Cómo se decide (al terminar las sesiones)

Con al menos 3 sesiones, Claude resume y propone; la decisión queda en un ADR.

- **Seguir con el flujo** si la mayoría completa las tareas 1 y 2 con a lo sumo una pista, nadie pide espontáneamente que se envíe solo y la facilidad media es 5 o más.
- **Ajustar el flujo** si las tareas se completan pero hay confusión repetida sobre cuándo enviar, mensajes que asustan (JSON, inglés), o la tarea 3 cansa. Ajustes posibles: menos mensajes por tarea (agrupar herramientas), mensajes más cortos o con explicación en español, un indicador más claro de "te toca enviar", el panel en `chrome.sidePanel`.
- **Reconsiderar el envío automático** (opcional por proveedor, apagado por defecto, nunca para Claude; ADR-0011) si dos o más personas lo piden sin que se lo sugieran o abandonan una tarea por cansancio de enviar.
- Las respuestas sobre tipos de archivo (preguntas 2.3 y 5.6) ordenan las herramientas de F3.

## Después de cada sesión

1. En las 2 horas siguientes, pasa tus notas a limpio con la [plantilla](notas-plantilla.md): un archivo `docs/validacion/sesiones/P<n>.md` por persona, sin nombres ni datos personales.
2. Si hubo un fallo del producto con diagnóstico, guárdalo aparte para Claude (no va al repositorio si tiene algo personal).
3. Con 3 sesiones o más, abre una sesión de Claude para el resumen (ver `docs/STATUS.md`).
