# TASK-082: Documentación pública y documentos legales

- Estado: Pendiente
- Fase: F4-D
- Depende de: TASK-074 (reembolsos y recuperación); TASK-046 y TASK-079 para los pasos de instalación (se puede empezar antes)
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

ADR-0047, punto 9: que cualquiera pueda saber, antes de instalar y antes de pagar, qué hace Agent Helper, qué datos salen del equipo, qué compra y en qué condiciones.

## Alcance

- Sitio en GitHub Pages desde una carpeta del repositorio, sin generadores con dependencias pesadas. Páginas:
  - Qué hace y por qué necesita un motor local.
  - Permisos que pide y cómo funcionan las aprobaciones.
  - Datos: qué se queda en el equipo y qué sale, a dónde y cuándo. Lista completa sacada del código: el sitio de IA (lo que la persona y sus tareas envían), Polar al activar (solo la clave), las descargas del entorno incluido (`uv`, Python, PyPI, Node), los conectores que la persona añade, el registro de MCP al buscar conectores. Sin telemetría.
  - Instalar, actualizar, desinstalar y verificar las descargas (SHA-256 en Windows y macOS).
  - Por qué aparecen avisos de seguridad al instalar (SmartScreen, Gatekeeper) y qué hacer sin desactivar ninguna protección.
  - Comprar, activar y recuperar una licencia; qué pasa al vencer la prueba.
  - Limitaciones del proyecto (ADR-0045, punto 3) y dependencia de los sitios de IA (ADR-0010).
- Documentos: privacidad (también para la tienda), condiciones de uso y licencia de usuario final (licencia sin vencimiento, sin garantías de mantenimiento, responsabilidad de la persona con los términos de cada sitio de IA y el riesgo para su cuenta), reembolsos alineados con la política de Polar.
- Páginas de usuario y documentos legales en los cuatro idiomas (ADR-0048). Qué versión manda si difieren es una pregunta legal (D13).
- Plantillas de GitHub Issues: error (con el informe para soporte opcional) y pregunta.
- README del repositorio con enlaces.

## Criterios de aceptación

- [ ] Cada conexión de red del producto aparece en la página de datos (revisión contra el código: clientes HTTP del motor y `fetch` de la extensión).
- [ ] Ninguna expresión prohibida por ADR-0045 en el sitio (la misma comprobación de TASK-078).
- [ ] Las cuatro versiones con las mismas secciones.
- [ ] Juan Diego revisa el español y el inglés y activa GitHub Pages (publicar es suyo).

## Evidencia

## Notas

- Esto no es asesoría legal; los documentos se basan en lo que hace el producto y en las políticas de Polar como comerciante de registro.
