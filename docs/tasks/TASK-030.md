# TASK-030: Prueba manual de DeepSeek

- Estado: Pendiente (al final de todo, por decisión de Juan Diego)
- Fase: F5 (antes del lanzamiento, junto a TASK-086)
- Depende de: TASK-024
- Modelo sugerido: Sonnet, esfuerzo medio (para ajustar el adaptador con el diagnóstico)

## Objetivo

Confirmar el adaptador `deepseek-web` (ADR-0024) en chat.deepseek.com real. Se separó de TASK-024 el 2026-12-02: Gemini quedó probado y Juan Diego decidió dejar DeepSeek para el final de todo.

## Alcance

- Desde un equipo personal (el portátil de trabajo bloquea los dominios de DeepSeek): instalar el kit, abrir chat.deepseek.com, aceptar el aviso del panel y hacer una tarea completa ("crea hola.txt con un saludo"), una vez con DeepThink activado.
- Si algo falla: diagnóstico del panel (Ayuda → "Copiar diagnóstico de la página") y ajuste del adaptador y de la variante `/d/` del sitio de pruebas.

## Criterios de aceptación

- [ ] Tarea completa en DeepSeek real en "aprobar y enviar", con el archivo creado y la respuesta final en el panel.
- [ ] Con DeepThink, la extensión lee la respuesta y no el razonamiento.
- [ ] El aviso de datos en China sale la primera vez y no vuelve tras aceptarlo.
- [ ] Antes de anunciar DeepSeek: revisar otra vez sus términos (ADR-0010, "Pendiente de verificación").

## Evidencia

## Notas

- Lo más frágil del adaptador: las clases de CSS modules cambian con cada versión, y la señal de "respondiendo" es que el botón de enviar queda activo con el cuadro vacío (ADR-0024).
