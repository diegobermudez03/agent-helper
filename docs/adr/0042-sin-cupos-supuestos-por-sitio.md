# ADR-0042: Sin cupos de mensajes supuestos por sitio: se reacciona a lo que dice la página

- Fecha: 2026-12-06
- Estado: Aceptada (decisión de Juan Diego). Reemplaza el cupo de mensajes y el aviso antes de empezar de ADR-0018 ("Protocolo v3: tarjeta, recuperación y presupuestos") y el contador de mensajes de ADR-0034.

## Contexto

Con TASK-040 y TASK-050 la extensión estimaba cuántos mensajes le quedaban a cada sitio (`SITE_QUOTA`: ChatGPT gratis, 10 cada 5 h), los contaba en `chrome.storage.local` (`usage`), se lo decía a la IA en cada mensaje ("About N more messages are left…") y, antes de empezar, el panel podía avisar "A ChatGPT no le quedan mensajes en esta ventana y una tarea así suele usar unos 6: puede quedarse a medias".

Juan Diego lo rechazó al verlo en uso: la cifra es una suposición nuestra (los sitios cambian sus cupos, por plan, por modelo y por hora), el aviso frena al usuario sin que el sitio haya dicho nada, y el producto no debe saber "esto es ChatGPT, por lo tanto el límite es X". Lo único fiable es lo que muestra la página.

## Decisión

- **Nunca se restringe ni se avisa por un cupo supuesto.** No hay cifras de mensajes por sitio en la extensión ni en el motor, no se cuentan los mensajes por sitio y la IA no recibe un cupo.
- **La señal es la página**: cuando el sitio no deja enviar (aviso de límite de uso, `page.state === 'limit'`), la extensión pide al motor un traspaso (`runs.new_conversation`, razón `provider`) y abre una conversación nueva del mismo sitio. Navegar no es enviar: se hace en todos los modos.
- **Si la conversación nueva tampoco deja enviar**, la tarea queda en la fase `limit` y el panel lo dice ("El chat no deja enviar mensajes, tampoco en una conversación nueva…") con "Seguir en Gemini/DeepSeek" (ADR-0034). Si la página vuelve a dejar enviar, la tarea sigue sola en esa conversación.
- **Empezar con el aviso visible** está permitido: la tarea prueba en una conversación nueva y avisa si tampoco deja.
- La conversación abierta para el traspaso pasa a ser la de la pestaña (`tab.conv`), aunque aún no tenga mensajes: si la tarea sigue en otro sitio desde ahí, la pestaña no la toma por una conversación ajena y sigue diciendo dónde está la tarea.
- **Compatibilidad**: `runs.start {messages_left}` se acepta y se ignora (lo mandaban las extensiones hasta la 0.31.0). La extensión 0.32.0 borra `usage` de `chrome.storage.local` al instalarse o actualizarse.

## Alternativas

- **Mantener la estimación solo como dato en el panel, sin bloquear**: sigue siendo una cifra inventada que el usuario lee como cierta; Juan Diego pidió que el producto no la tenga.
- **Aprender el cupo de cada usuario observando cuándo aparece el aviso**: sigue presuponiendo un cupo fijo por ventana y añade estado; el aviso de la página ya llega a tiempo.
- **Pasar directo a otro sitio al ver el límite**: el límite puede ser de esa conversación (o del modelo elegido en ella); una conversación nueva del mismo sitio cuesta poco y mantiene al usuario donde eligió trabajar.

## Consecuencias

- El primer mensaje y los siguientes ya no llevan la línea del cupo (en ChatGPT gratis, ~100 bytes menos por mensaje).
- Quedan los topes por sitio y plan de tamaño de mensaje, de conversación y de lectura (`service.SiteBudget`, `assistedSites`): no restringen cuántos mensajes se mandan, sino cuánto texto cabe en uno. Si también deben depender solo de lo que dice la página es una decisión abierta (ver TASK-067).
- El sitio de pruebas sigue con `?limit_after=<variante>:<n>`; el límite es por variante y `count_key`, así que la conversación nueva de la misma variante también queda bloqueada. Prueba: `E2E_ONLY=switch node scripts/extension-e2e.mjs`.
- Extensión 0.32.0.
