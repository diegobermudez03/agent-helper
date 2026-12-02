# TASK-018: Proyecto separado del directorio, con memoria

- Estado: Pendiente
- Fase: F2
- Depende de: —
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Separar el proyecto (contexto, memoria, historial, chats de cualquier proveedor) del directorio de trabajo del agente (ADR-0016). Directorio por defecto: la carpeta personal del usuario.

## Alcance

- Migración: `projects` deja de identificarse por `root_path`; el directorio pasa a ser un dato del proyecto (o del chat) que se puede cambiar. Migrar los proyectos existentes sin perder historial.
- Memoria del proyecto: texto editable guardado por el motor; métodos para leerla, actualizarla (desde el bloque final del protocolo, TASK-019) y editarla a mano.
- Directorio por defecto: `os.UserHomeDir()`; el diálogo de carpetas (ADR-0015) lo cambia.
- Revisar protecciones con la carpeta personal como raíz: exclusión de secretos, rutas sensibles (`~/.ssh`, `~/Library`, llaveros, configuración de navegadores), límites de lectura y búsqueda para que no recorra todo el disco.

## Criterios de aceptación

- [ ] Un proyecto sin elegir carpeta trabaja desde la carpeta personal y no puede leer rutas sensibles.
- [ ] Cambiar el directorio no cambia el proyecto ni su memoria.
- [ ] Los proyectos y ejecuciones existentes siguen accesibles tras la migración.

## Evidencia

## Notas
