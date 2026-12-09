# ADR-0045: Proyecto personal con pago único desde USD 3,99, Polar y sin infraestructura propia

- Fecha: 2026-12-07
- Estado: Aceptada (decisión de Juan Diego del 2026-12-07; el diseño de detalle es de Claude). Reemplaza la parte comercial de `PROJECT.md` (Paddle, Firebase Auth, Cloud Run, Firestore, licencias Ed25519, tres instalaciones por cuenta, reserva de USD 0,50 por compra, receptor de telemetría en Cloudflare), la recomendación de precio de la [auditoría del 2026-12-05](../auditoria/2026-12-05-beta-y-producto.md) (D5: pago único de USD 19 a 29 con un año de actualizaciones) y la parte de ADR-0003 que preveía construir un receptor de telemetría. La licencia local se detalla en ADR-0046, la distribución en ADR-0047, los idiomas en ADR-0048 y el orden de plataformas en ADR-0049.

## Contexto

El brief (`PROJECT.md`, tomado del Word del 2026-11-29) planeaba un negocio con infraestructura propia: cuentas en Firebase Auth, API de compras en Cloud Run con Firestore, Paddle como comerciante de registro con webhooks, licencias firmadas con Ed25519 ligadas a la instalación, hasta tres instalaciones por cuenta, un receptor de telemetría opcional y una reserva de USD 0,50 por compra para operar 36 meses. El precio (D5) seguía abierto; la auditoría recomendó subirlo a USD 19–29 para financiar el mantenimiento de los adaptadores.

Hechos comprobados el 2026-12-07:

- **Nada de eso existe en código.** Una búsqueda en `engine/`, `extension/`, `kit/`, `scripts/` y `desktop/` no encuentra pagos, cuentas, licencias, verificaciones ni telemetría remota. El único envío de datos fuera del equipo que hace el producto es el que pide la persona (el chat del sitio, conectores, descargas del entorno incluido, el registro de MCP en `mcp_search`).
- El repositorio es público y no tiene archivo de licencia en la raíz (solo `engine/internal/pdf/LICENSE` y las de `uv` en `kit/licencias`).

Juan Diego redefine el proyecto. Agent Helper no es una startup ni un negocio que deba sostenerse a largo plazo: es un proyecto personal que puede ser útil a otras personas y del que quiere obtener algún beneficio económico. Motivos:

- Es una herramienta local, sin componentes centrales que la hagan difícil de replicar; otras personas pueden construir algo parecido con asistentes de programación.
- Depende de plataformas externas (ChatGPT, Gemini, DeepSeek) cuyas interfaces y condiciones cambian; no se puede garantizar que las integraciones sigan funcionando.
- Un precio alto o una suscripción le quitan atractivo frente a alternativas profesionales como Claude Code.
- El proyecto no debe convertirse en una obligación económica, operativa ni profesional para quien lo desarrolla.

Lo que se vende es **conveniencia**: que alguien prefiera pagar unos pocos dólares por una herramienta que ya existe y funciona, en vez de invertir su tiempo en construir una equivalente.

## Decisión

### 1. Filosofía

- No se busca maximizar el ingreso por comprador ni construir infraestructura comercial. Se buscan los menores costos, obligaciones y barreras de adquisición.
- La simplicidad prevalece sobre la protección comercial estricta.

### 2. Modelo de monetización

| Concepto | Decisión |
|---|---|
| Precio mínimo | USD 3,99 |
| Modalidad | Pago único |
| Precio | "Paga lo que quieras" (Pay What You Want) con mínimo obligatorio |
| Importe sugerido por defecto | USD 3,99 |
| Importe máximo | Ninguno puesto por nosotros; el que permita el proveedor de pagos |
| Prueba gratuita | 14 días, sin tarjeta, sin cuenta |
| Cuenta propia de Agent Helper | No |
| Suscripción | No |
| Vencimiento de la licencia | Ninguno |
| Límites tras activar | Ninguno impuesto comercialmente por Agent Helper |
| SLA, soporte dedicado, mantenimiento o actualizaciones garantizadas | No |

- Todos los compradores tienen exactamente las mismas funciones, paguen USD 3,99 o más. No hay planes, niveles, funciones exclusivas ni suscripciones.
- La comunicación dice que la persona apoya un proyecto independiente y desbloquea su uso sin restricciones comerciales. Formalmente es la compra de una licencia de software, no una donación: hay una contraprestación.

### 3. Garantías y compromisos

Una licencia sin vencimiento no es una garantía de funcionamiento indefinido. La persona compra una licencia que no caduca, pero eso **no** significa que:

- Agent Helper vaya a funcionar indefinidamente, ni que las integraciones con ChatGPT, Gemini u otros sigan siendo compatibles.
- El desarrollador siga trabajando en el proyecto, corrija errores, publique versiones nuevas o mantenga un periodo mínimo.
- Haya soporte personalizado o SLA.

El proyecto recibirá actualizaciones cuando el desarrollador tenga tiempo e interés.

- **Prohibido** en cualquier texto (panel, tienda, Polar, documentación, publicidad): "lifetime support", "guaranteed lifetime access", "soporte de por vida", "actualizaciones garantizadas" o cualquier expresión que se pueda leer como garantía de funcionamiento o mantenimiento futuro.
- **Permitido**: que la licencia no vence y que no hay pagos recurrentes.
- Las condiciones se muestran **antes del pago** (panel, página del producto en Polar y documentación pública), respetando las obligaciones legales y de protección al consumidor aplicables. No ofrecer mantenimiento garantizado no elimina las responsabilidades legales de vender software.

### 4. Proveedor de pagos: Polar (preferido; documentación validada el 2026-12-09, pendiente el sandbox y la revisión de Polar)

[Polar](https://polar.sh/) es el proveedor preferido porque, según lo que anuncia, gestiona pagos, productos con precio variable y claves de licencia sin infraestructura propia. Configuración objetivo:

- Producto: "Agent Helper License", compra única, "Pay What You Want", mínimo y sugerido USD 3,99, sin máximo propio si Polar lo permite.
- Beneficio: License Key, sin vencimiento, sin límite de activaciones ni de uso.
- Checkout: página alojada por Polar.

Se delega en Polar, en la medida en que lo permita: procesamiento de pagos, checkout, generación, entrega y recuperación de licencias, validación inicial de la clave, gestión comercial de las compras, impuestos como comerciante de registro (Merchant of Record), reembolsos y demás operaciones comerciales.

**Actualización 2026-12-09 (TASK-074, [docs/research/polar.md](../research/polar.md)): veredicto "viable con condiciones".** Lo de abajo se comprobó en la documentación pública de Polar, no con una cuenta ni con llamadas reales; lo que la documentación no dice queda como inferencia o pregunta abierta en ese informe. La condición principal es la política de uso de Polar, que decide "en su absoluta discreción" y tiene artículos que un revisor podría leer contra este producto (operar los sitios de IA de terceros): se pregunta a soporte antes de TASK-077.

**Lo que había que comprobar** antes de implementar la activación (TASK-077) hay que comprobar en la documentación vigente de Polar (TASK-074) y en su sandbox (TASK-075):

- Que "Pay What You Want" y License Keys funcionan juntos, con mínimo de USD 3,99 y sin máximo.
- Que Polar acepta comercializar Agent Helper tal como es (una extensión que opera chats web de terceros con la cuenta del usuario y un motor local que ejecuta comandos), y que sus políticas permiten el modelo.
- Que se puede cobrar y recibir pagos como desarrollador en Colombia.
- Que su API pública valida una clave desde el motor sin credenciales privadas del vendedor, y que permite comprobar que la clave es del producto o beneficio correcto, no solo que existe.
- Las comisiones reales y los mecanismos para recuperar una licencia comprada.

No se oculta ni se tergiversa cómo funciona el producto para obtener la aprobación de Polar. Si Polar no resulta viable, se evalúan alternativas con las mismas prioridades (comerciante de registro, precio variable con mínimo, claves de licencia con validación pública, sin backend propio) y se registra la elegida en un ADR nuevo. Un backend propio solo entra con una decisión explícita nueva.

### 5. Sin infraestructura comercial propia

Arquitectura objetivo: cero servidores, cero bases de datos remotas, cero costos recurrentes de infraestructura, cero sistemas de autenticación, cero cuentas de Agent Helper, cero procesamiento de pagos propio y cero webhooks comerciales propios (si Polar permite evitarlos).

Salen del plan: Firebase Auth, Firestore, Cloud Run, Paddle, el backend comercial y su API (`/v1/offer`, `/v1/checkout`, `/v1/purchases`, webhooks, `/v1/access/activate`), el registro de usuarios, las licencias propias con Ed25519, los webhooks de pagos, el seguimiento centralizado de usuarios activos, la telemetría remota (también el receptor opcional de ADR-0003), la identificación centralizada de dispositivos, la verificación periódica de licencias y la reserva por comprador para financiar infraestructura.

El motor local en Go sigue siendo el centro del producto. La arquitectura comercial se limita a:

1. Extensión de Chrome.
2. Motor local.
3. Almacenamiento local.
4. Polar como proveedor externo de pagos y licencias.

Una instalación ya activada no necesita ningún servicio mantenido por el desarrollador para seguir funcionando.

### 6. Protección comercial: lo justo

No se busca un licenciamiento imposible de vulnerar. Se acepta que alguien con conocimientos técnicos pueda modificar el código, compilar su versión, tocar el almacenamiento local, reiniciar la prueba, compartir una licencia, quitar las restricciones o seguir usando una instalación activada tras un reembolso. El objetivo es que pagar USD 3,99 sea más fácil que vulnerar el sistema para la mayoría.

No se desarrollan: huellas del dispositivo, detección de fraude, DRM, ofuscación agresiva, revocación remota propia, sincronización centralizada de activaciones, seguimiento invasivo ni infraestructura antipiratería.

**Esto no reduce la seguridad del usuario.** Se conservan todos los mecanismos de seguridad: aprobación de comandos y cambios, límites de raíz, modos de permisos, guarda de contenido externo, deshacer, aislamiento, Native Messaging restringido al id de la extensión, secretos en el llavero y protección de datos. Se aceptan riesgos comerciales, no riesgos para quien usa el producto.

### 7. Experiencia de compra

No debe parecer la contratación de un servicio empresarial ni usar técnicas agresivas de conversión. Ejemplo conceptual (el texto final lo fija TASK-078, en los cuatro idiomas de ADR-0048):

> **Enjoying Agent Helper?**
> Agent Helper is an independent side project designed to make your existing AI tools more useful. If it has saved you time, you can support the project and unlock unlimited Agent Helper usage with a one-time payment starting at $3.99. You can choose to contribute more if you wish.
> One-time payment · No subscription · No additional Agent Helper account · No license expiration.
> Future compatibility, updates and continued development are not guaranteed.
> **Support & Unlock** · **I already have a license**

El panel informa: días que quedan de prueba, estado de activación, precio mínimo, ausencia de suscripción, cómo recuperar una licencia y las condiciones del producto. La elección del importe y el pago se hacen en el checkout de Polar; Agent Helper no los duplica.

### 8. Presupuesto objetivo

| Concepto | Costo inicial | Costo recurrente |
|---|---:|---:|
| Chrome Web Store (cuenta de desarrollador) | USD 5 | USD 0 |
| GitHub Releases, GitHub Actions, GitHub Pages | USD 0 | USD 0 |
| Instalador de Windows (Inno Setup), sin firma comercial | USD 0 | USD 0 |
| Instalador de macOS (`.pkg`), firma ad hoc, sin Apple Developer Program | USD 0 | USD 0 |
| Backend y base de datos remotos | USD 0 | USD 0 |
| Polar | USD 0 | Comisión por venta |
| **Total fijo objetivo** | **USD 5** | **USD 0** |

- Son objetivos de planificación: cada importe se verifica con el proveedor antes de usarlo (la tarifa de la tienda en TASK-084, Polar en TASK-074). No se dan por garantizados los límites gratuitos de GitHub ni de nadie.
- Comisiones por transacción, impuestos, reembolsos y costos de recibir el dinero en Colombia van aparte. Medidos en TASK-074 (2026-12-09, plan Starter): 5 % + 0,50 USD por venta (+1,5 % con tarjeta de fuera de EE. UU.), de modo que de 3,99 llegan ~3,29 USD, de 5 llegan ~4,25 y de 10 llegan ~9,00; retirar cuesta 0,25 % + 0,25 USD (más 2 USD si no hubo retiros en 30 días) con mínimo de 10 USD, y una sola disputa cuesta 15 USD. Sin contar el impuesto sobre la renta ni lo que cobre el banco. Polar cambia sus tarifas: volver a mirarlas antes de lanzar.
- Ya no hay reserva por comprador: no hay infraestructura que sostener.
- Aunque no haya ninguna venta, mantener el proyecto publicado no cuesta nada recurrente.

### 9. Si el proyecto se deja de mantener

La arquitectura permite dejarlo sin obligaciones indefinidas. Idealmente se podrá (archivar el producto está documentado; que las claves ya emitidas sigan validando no lo dice la documentación y se prueba en TASK-075): desactivar las compras nuevas en Polar, conservar los artefactos publicados, dejar que las instalaciones activadas sigan funcionando mientras sus dependencias externas lo permitan, y dejar de operar sin apagar servidores (no los hay). Publicar una última versión sin restricciones comerciales queda como posibilidad futura, no como compromiso ni como función obligatoria.

### 10. Telemetría

No hay telemetría remota ni receptor, tampoco opcional. Las métricas de ADR-0040 se quedan en el equipo y solo salen si la persona las copia. Los fallos se conocen por GitHub Issues, donde la persona pega, si quiere, el informe para soporte de ADR-0030.

## Hechos y supuestos

| Afirmación | Estado |
|---|---|
| No hay código de pagos, cuentas, licencias ni telemetría que retirar | Verificado (2026-12-07, búsqueda en el repositorio) |
| El repositorio es público y no tiene licencia en la raíz | Verificado (2026-12-07) |
| Polar tiene "Pay What You Want" (mínimo desde 0,50 USD, máximo opcional) y License Keys sin vencimiento ni límite de activaciones | Verificado en la documentación (2026-12-09). Que funcionen juntos: **inferencia**, TASK-075 |
| Validación pública de claves sin token, comprobando organización y beneficio (no producto) | Verificado en la documentación (2026-12-09); ADR-0046 ajustado |
| Polar paga a Colombia (Stripe Connect Express, cuenta bancaria colombiana en pesos) | Verificado en la documentación (2026-12-09). Persona natural: **por confirmar** al abrir la cuenta |
| Polar acepta este tipo de producto | **Abierto**: sin categoría que lo nombre; artículos 5, 6 y 18 de su política y la categoría restringida de IA podrían invocarse. Pregunta a soporte y revisión de la organización (TASK-075, TASK-086) |
| Comisiones de Polar | Verificado (2026-12-09): plan Starter 5 % + 0,50 USD por venta, +1,5 % con tarjeta de fuera de EE. UU.; de 3,99 llegan ~3,29; retiro 0,25 % + 0,25 USD y mínimo 10 USD; disputa 15 USD |
| Archivar el producto deja las claves validando | **Inferencia**: probar en el sandbox |
| La cuenta de la Chrome Web Store cuesta USD 5 una sola vez | **Hipótesis** (dato de Juan Diego): TASK-084 |
| GitHub Releases, Actions y Pages gratis para un repositorio público | **Hipótesis** razonable, no garantizada: TASK-073 y TASK-080 |

## Alternativas descartadas

- **Pago único de USD 19–29 con un año de actualizaciones** (auditoría del 2026-12-05): más ingreso por comprador, pero crea la expectativa de mantenimiento que este ADR rechaza y sube la barrera de compra frente a alternativas profesionales.
- **Suscripción baja**: ingreso recurrente a cambio de una obligación recurrente; contradice la filosofía.
- **Backend propio con Firebase, Cloud Run, Firestore y Paddle** (brief original): costos fijos, servidores que mantener y que apagar, y datos de usuarios que custodiar.
- **Licencias propias firmadas con Ed25519**: necesitan un servicio que firme tras cada compra, es decir, un backend.
- **Donación sin licencia**: no da a nadie un motivo para pagar; y legalmente hay contraprestación igual.
- **Gratis sin monetización**: posible más adelante, si se abandona la monetización (punto 9).

## Consecuencias

- `PROJECT.md` y `ROADMAP.md` se reescriben en su parte comercial y de distribución. Fichas nuevas TASK-072 a TASK-087; TASK-065 queda sustituida; TASK-043 a TASK-046 cambian de fase o de alcance.
- D5 (precio) queda decidida. D2 (licencia offline) se redefine en ADR-0046. D6 y D7 (firma de Apple y de Windows) se deciden en ADR-0047. D9 (Chrome Web Store) entra en el presupuesto; falta abrir la cuenta. Nace D12 (licencia del código fuente, TASK-083).
- La auditoría del 2026-12-05 conserva su texto; una nota al principio dice qué recomendaciones quedan superadas.
- Toda función futura que necesite un servicio remoto propio exige un ADR nuevo.
- Riesgos aceptados: los del punto 6, la dependencia de los sitios de IA (ADR-0010) y que la recuperación de una licencia perdida depende de que Polar siga operando (ADR-0046).
