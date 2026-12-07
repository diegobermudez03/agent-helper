# TASK-064: Pasos y entregables legibles para quien no programa

- Estado: Pendiente
- Fase: F3-X
- Depende de: TASK-062, TASK-072
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que alguien que no sabe qué es un parche entienda qué está haciendo la IA y encuentre lo que produjo. Hoy los pasos se ven como `read_file README.md: hecho` en letra monoespaciada y, si la tarea creó un documento, el panel no lo enseña.

## Alcance

- **Pasos en lenguaje llano**: "Leyó 3 archivos", "Buscó 'factura' en la carpeta", "Quiere crear informe.docx", "Ejecutó un programa (terminó bien)". El detalle técnico (herramienta, argumentos, salida) queda plegado en cada paso. La traducción vive en una tabla por herramienta en el panel; una herramienta sin entrada muestra su nombre.
- **Resumen en vivo**: una línea con lo que pasa ahora y cuántos mensajes lleva la tarea, en vez de la lista completa abierta.
- **Entregables**: al terminar, "Archivos de esta tarea" con los creados y cambiados, cada uno con "Abrir" y "Mostrar en la carpeta" (los hace el host, como el diálogo de carpetas; nuevo `host.open_path` limitado a rutas que la tarea tocó dentro de las raíces del proyecto).
- **Tarjetas de aprobación**: primero qué va a pasar en una frase ("Crear un archivo nuevo: notes.txt, 1 línea"), después el diff o el comando. Para un documento generado por un script, decir qué archivo va a aparecer si el comando lo nombra.
- Los textos de los pasos (la tabla por herramienta) van en los cuatro catálogos (ADR-0048).
- **Vista para quien sí programa**: un ajuste "Mostrar detalle técnico" deja los pasos como hoy.

## Criterios de aceptación

- [ ] `host.open_path` rechaza rutas fuera de las raíces del proyecto, enlaces simbólicos y archivos que la tarea no tocó (pruebas en `internal/nmhost` y `cmd/agentd-host`); en pruebas se reemplaza por un comando simulado, como el selector.
- [ ] E2E (`E2E_ONLY=deliverables`): una tarea crea un archivo y el panel lo lista; "Abrir" llama al host con esa ruta tras un clic real.
- [ ] Capturas de una tarea con seis herramientas distintas sin ningún nombre de herramienta visible por defecto.
- [ ] El guion de validación con personas (TASK-017) se actualiza con estas pantallas.

## Evidencia

## Notas

- Abrir un archivo lanza un programa del usuario: solo con clic real, nunca por orden de la IA.
