# ADR-0003: La beta funciona sin receptor de telemetría

- Fecha: 2026-11-29
- Estado: Aceptada. ADR-0045 (2026-12-07) la extiende al producto publicado: no habrá receptor ni telemetría remota, tampoco opcional, así que la frase sobre construir el receptor "cuando se decida observar una cohorte" queda sin efecto.

## Contexto

El documento rector pide que la app funcione con la telemetría apagada y que el receptor se pueda cerrar sin tocar compras ni licencias. Es una de las primeras decisiones de costo.

## Decisión

No hay receptor público de métricas en la beta. El motor no hace ninguna solicitud de telemetría si no tiene un permiso firmado vigente; sin permiso, no consulta configuración ni intenta enviar. El receptor (Worker Free + Durable Object con cupo) se construye solo cuando se decida observar una cohorte.

## Consecuencias

Costo cero de observabilidad al inicio. Los fallos de interfaz se diagnostican con reportes manuales de los pilotos hasta que se active una cohorte.
