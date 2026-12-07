# ADR-0039: Replanificación tras la beta del protocolo

- Fecha: 2026-12-05
- Estado: Aceptada (las decisiones marcadas "Juan Diego" siguen abiertas). ADR-0045 a ADR-0049 (2026-12-07) deciden D5, D6 y D7, mueven Windows al final y añaden las fases de licencia, distribución y lanzamiento; D8, D10 y D11 siguen abiertas.
- Contexto completo: [auditoría del 2026-12-05](../auditoria/2026-12-05-beta-y-producto.md)

## Contexto

Juan Diego probó el protocolo v2 con la misma pregunta abierta en cuatro combinaciones de chat y plan. Los planes de pago completaron trabajo real; ChatGPT gratis abrió siete conversaciones, no terminó y acabó sin reconocer sus herramientas. Las cuatro pruebas coincidieron en varios cambios (formato de respuesta, aprobación por lote, carpeta de trabajo, conectores). A la vez se auditó el producto completo: primer uso, panel, capacidades, distribución y negocio.

## Decisiones

1. **Medir antes de cambiar.** El motor guarda métricas por tarea (mensajes, bytes, errores de formato por tipo, traspasos, aprobaciones, resultado) y existe un banco fijo de tareas de prueba. TASK-048 sustituye a TASK-025. Ningún tope por sitio se cambia sin una medición que lo respalde.
2. **Protocolo v3.** Un solo cambio de versión que reúne tres cosas (TASK-049, 050 y 051):
   - JSON solo para argumentos cortos; la respuesta final, la memoria y el contenido largo de archivos van en bloques delimitados fuera del JSON. El lector repara lo que puede sin gastar un mensaje.
   - Una tarjeta corta del protocolo en cada mensaje del motor, y el catálogo completo cuando la IA deja de seguirlo. Esto cambia ADR-0018 ("las instrucciones van una vez por conversación").
   - Cada comando arranca en la carpeta del proyecto, el resultado separa el estado de la llamada del resultado del proceso, y las herramientas duplicadas se unen.
3. **El proyecto nace con una carpeta elegida.** La carpeta personal deja de ser el valor por defecto y pasa a ser una opción explícita con aviso. Cambia ADR-0017. Motivo: ruido (500 entradas), privacidad y la evidencia de la beta, donde las IA recorrieron repositorios ajenos a la prueba.
4. **Aprobar por intención.** Parche de varios archivos con una revisión, "Aprobar todo" por paso y reglas de confianza acotadas a un comando y una carpeta. La guarda de contenido externo (ADR-0029) queda por encima de cualquier regla. Amplía ADR-0021.
5. **La IA puede proponer un conector**; nunca lo instala sola. La propuesta se aprueba en el panel y cuenta como acción con guarda. Amplía ADR-0022 y ADR-0036.
6. **El panel se reorganiza alrededor de la conversación** y se documenta en `docs/DESIGN.md` (tokens, escala tipográfica, vocabulario). Los ajustes salen del pie a una vista propia.
7. **Orden.** Protocolo v3 y experiencia antes que Windows (TASK-043 a 046 portan código que TASK-051 y TASK-054 cambian) y antes de la validación con personas (TASK-017), que pasa a depender de una segunda beta con el banco de pruebas (TASK-066).
8. **Sin índice de símbolos ni herramientas por lenguaje.** Se mantiene ADR-0021. El mapa de la carpeta (TASK-052) es genérico: árbol resumido y archivos de reglas.

## Abiertas (Juan Diego)

D5 precio, D6 Apple Developer, D8 público del lanzamiento, D9 Chrome Web Store, D10 modo de envío en el primer uso, D11 nombre. Opciones, efecto y recomendación en la auditoría y en `ROADMAP.md`.

## Alternativas descartadas

- **Bajar solo el tope de conversación de ChatGPT gratis.** Reduce la pérdida de instrucciones pero multiplica los traspasos, cada uno con un mensaje extra de notas y las instrucciones completas otra vez. No arregla un ciclo largo dentro de una conversación.
- **Reenviar las instrucciones completas en cada mensaje.** Gasta varios KB por mensaje en un contexto pequeño. La tarjeta corta cuesta unos cientos de bytes.
- **Seguir con JSON estricto y mejorar los mensajes de corrección.** Cada corrección sigue costando un mensaje del cupo.
- **Modo sandbox o worktree por defecto.** Complejidad alta para un riesgo que deshacer ya cubre en los archivos; para comandos basta una instantánea de git, que queda para después.
- **Portar a Windows primero.** Duplicaría el trabajo del protocolo v3 en dos sistemas.

## Consecuencias

- El texto que ve la IA cambia: llega a una conversación abierta solo con un ciclo de `fresh_conversation` (ADR-0018). La marca pasa a `[agent-helper:3 …]`; el motor sigue leyendo respuestas v2 de tareas en curso al actualizar.
- Los guiones del sitio de pruebas y de `chatSim` que cierran con JSON siguen valiendo (v3 acepta el formato v2) y se añaden guiones con el formato nuevo.
- Los proyectos existentes en la carpeta personal siguen funcionando; el panel ofrece elegir una carpeta.
- `PROJECT.md` queda desactualizado en la forma del producto (habla de una app de escritorio) y en el precio; se corrige cuando Juan Diego decida D5 y D8.
