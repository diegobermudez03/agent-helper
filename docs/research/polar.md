# Polar: validación de documentación y políticas (TASK-074)

Consulta: 2026-12-09. Fuentes: documentación pública de Polar (`https://polar.sh/docs/...`; `docs.polar.sh` redirige con 301) y sus textos legales (`https://polar.sh/legal/...`). No se creó ninguna cuenta ni se llamó a ninguna API: todo sale de texto publicado. La lectura la hicieron tres subagentes de Claude; las citas son fragmentos cortos tal como las devolvieron y **no se volvieron a cotejar una por una contra la página**. Antes de apoyarse en una cifra que mueva dinero (comisiones, mínimo de pago), mirarla en la página citada. Las políticas cambian: cada dato lleva la fecha de consulta.

Convención: **Hecho** = dicho por la fuente; **Inferencia** = deducido, sin texto que lo diga; **Abierto** = no se encontró.

## Veredicto

**Viable con condiciones.** La parte técnica y de precio encaja con ADR-0045 y ADR-0046 casi tal cual. Hay un ajuste en el diseño (no se "activa", solo se valida) y un riesgo que la documentación no resuelve: si la política de uso de Polar admite este producto.

Condiciones antes de TASK-077 y del lanzamiento:

1. **Política de uso (la duda seria).** Polar decide "en su absoluta discreción" y la lista de prohibidos "no es exhaustiva". Hay puntos que un revisor podría leer contra Agent Helper (sección 8). Preguntar a soporte de Polar antes de gastar trabajo en TASK-077, con el texto de la sección "Preguntas para el soporte de Polar".
2. **Cuenta de vendedor en Colombia**: confirmar con la verificación real que una persona natural puede crear la cuenta de pagos (Stripe Connect Express) y que hace falta una cuenta bancaria colombiana en pesos.
3. **Cerrar compras sin romper claves**: archivar el producto está documentado, pero que las claves ya emitidas sigan validando tras archivar **no** lo dice el texto. Se prueba en el sandbox (TASK-075).
4. **Mostrar la tienda y las condiciones con honestidad** (ADR-0045): la descripción del producto debe ser exacta (Polar lo exige y prohíbe lo "engañoso").

Como no hay un bloqueo, no se evalúan Lemon Squeezy ni Gumroad. Si soporte de Polar rechaza el producto, se abre ese estudio y un ADR nuevo.

## Respuestas a las once preguntas

### 1. Producto "Pay What You Want"

- **Hecho**: existe el tipo "Pay what you want", `amount_type: custom`, con `minimum_amount`, `maximum_amount` y `preset_amount` (`/docs/features/products.md`: "Pay what you want | `custom` | `minimum_amount`, `maximum_amount`, `preset_amount`").
- **Hecho**: el mínimo en dólares admite 0,50 como valor más bajo ("USD: 0.5"), así que 3,99 es válido. Con mínimo 0 sería "gratis o paga lo que quieras" (`/docs/api-reference/current/products/create-product.md`).
- **Hecho**: el máximo es opcional; el tope por moneda aparece como "USD: 999,999.99" (mismo enlace). No hay otro tope de producto.
- **Hecho**: existe el campo `preset_amount`, el importe que se muestra al abrir. Su descripción exacta salió de un resumen, no de texto literal: confirmar en el sandbox que se puede fijar en 3,99.
- **Hecho**: "a custom price cannot be combined with a fixed or seat-based price": un producto, un solo modo de precio.
- **Abierto**: ninguna página trata PWYW junto a las claves de licencia. No hay texto que lo prohíba; se prueba en el sandbox (TASK-075).

### 2. Beneficio License Keys

Fuente: `/docs/features/benefits/license-keys`.

- **Hecho**: sin vencimiento por defecto ("No expiry"); `properties.expires` es opcional. Límite de activaciones opcional (`properties.activations.limit`) y límite de uso opcional (`properties.limit_usage`, por defecto ilimitado). Los cambios de estas opciones valen también para claves ya emitidas.
- **Hecho**: formato = prefijo opcional (`properties.prefix`) más el cuerpo que genera Polar. Ejemplo de la documentación: `ACME-1C285B2D-6CE6-4BC7-B8BE-ADB6A7E304DA`. Otras reglas de formato: abierto. El motor no debe asumir longitud ni alfabeto: pasa la clave tal cual la pegó la persona, sin espacios en los extremos.
- **Hecho**: estados `granted`, `disabled` y `revoked`; solo `granted` valida ("Yes, unless expired").
- **Hecho**: entrega: "After paying, the customer finds the key in the Customer Portal". Si el correo de compra lleva la clave: abierto (los correos enlazan al portal).
- **Hecho**: cada cliente recibe su propia clave por beneficio, y puede rotarla en el portal ("The old string stops validating immediately").

### 3. API pública de validación

Fuentes: `/docs/features/benefits/validate-license-keys`, `/docs/api-reference/current/customer_portal/validate-license-key`, `/docs/api-reference/2026-10/customer_portal/activate-license-key`, `/docs/api-reference/current/introduction`.

- **Hecho**: `POST /v1/customer-portal/license-keys/validate`. Sin autenticación: "This endpoint doesn't require authentication and can be safely used on a public client". Lo mismo para `activate` y `deactivate`.
- **Hecho**: parámetros de `validate`: obligatorios `key` y `organization_id`; opcionales `activation_id`, `benefit_id`, `customer_id`, `increment_usage`, `conditions`.
- **Hecho**: respuesta 200 (`ValidatedLicenseKey`): `id`, `organization_id`, `customer_id`, `benefit_id`, `key`, `display_key`, `status` (solo `granted`), `limit_activations`, `usage`, `limit_usage`, `validations`, `last_validated_at`, `expires_at`, `activation`.
- **Hecho**: un 404 cubre clave inexistente, revocada, desactivada o vencida, y también que no coincidan el beneficio o el cliente. **Consecuencia**: el motor no puede distinguir "no existe" de "revocada" ni de "de otro beneficio"; los tres son "no válida". ADR-0046 prometía distinguirlos y se ajusta.
- **Hecho**: cómo rechazar una clave de otro producto de la misma organización: pasar `benefit_id` (la documentación lo pide cuando la organización vende más de un beneficio de claves). No hay `product_id` en estos endpoints: la comprobación es por beneficio. Hay que crear un beneficio propio para Agent Helper y no reutilizarlo en otro producto.
- **Hecho**: límites: "Unauthenticated validation, activation, and deactivation endpoints are limited to 3 requests per second in both environments." Superarlo da 429 con `Retry-After`. Para una activación puntual alcanza de sobra.
- **Hecho, y cambia el diseño**: "Skip this step if the benefit has no activation limit. Activating a key without Limit Activations returns 403." **Con un beneficio sin límite de activaciones no se activa nunca**: se valida con la clave. ADR-0046 admitía "una activación con etiqueta fija" y queda descartado.
- **Hecho**: existe una variante con token de organización (`/v1/license-keys/validate`, scope `license_keys:write`). No se usa: ADR-0046 prohíbe cualquier token del vendedor en el producto.
- **Inferencia**: `GET /v1/customer-portal/license-keys/{id}` pide sesión de cliente: no sirve para el motor.

### 4. Sandbox

Fuente: `/docs/integrate/sandbox`.

- **Hecho**: panel en `https://sandbox.polar.sh/start`; API en `https://sandbox-api.polar.sh` (los endpoints del portal en `/v1/customer-portal/license-keys/...`). Se crea una cuenta y una organización aparte de las de producción.
- **Hecho**: "fully isolated": datos, usuarios, tokens y organizaciones aparte; tarjeta de prueba 4242 4242 4242 4242; no mueve dinero real.
- **Hecho**: los correos al cliente solo llegan a miembros de la organización de pruebas (hay que comprar con un correo del equipo de la organización). Límite general: 100 solicitudes por minuto frente a 500 en producción.
- **Consecuencia**: los identificadores (organización, beneficio) del sandbox y de producción son distintos; el motor lleva los dos conjuntos y la URL base según la compilación (ADR-0046, punto 7).

### 5. Comerciante de registro: impuestos, reembolsos, contracargos

Fuentes: `/docs/merchant-of-record/introduction.md`, `/docs/features/refunds.md`, `/docs/features/disputes.md`, `/docs/merchant-of-record/supported-countries.md`.

- **Hecho**: impuestos: "As your Merchant of Record, Polar takes on the liability for sales tax in every country you sell to." Usa Stripe Tax; Polar se registra, declara y paga. Sigue siendo de Juan Diego: "You're still responsible for income tax on your earnings in your own country." Trato del IVA colombiano: abierto.
- **Hecho**: reembolsos: los emite el vendedor (panel, CLI o API); Polar también puede reembolsar por su cuenta para evitar un contracargo, hasta 60 días después de la compra. Plazo máximo del vendedor: abierto.
- **Hecho**: qué pasa con la clave al reembolsar: **no se revoca sola**. `revoke_benefits` vale `false` por defecto en la API (el panel lo marca para compras únicas). Se revoca sola cuando Polar reembolsa por prevención de disputa y cuando una disputa termina en "prevented" o "lost". Coincide con ADR-0046, punto 4: tras activar no se vuelve a preguntar a Polar.
- **Hecho**: contracargos: el cliente puede abrirlos hasta 120 días después; objetivo de Polar para la organización: 0,4 % ("Polar holds organizations to a 0.4% chargeback rate"); tarifa de disputa 15 USD descontados "whatever the outcome"; un pedido en disputa no se puede reembolsar. Con un precio de 3,99, **una sola disputa cuesta casi cuatro ventas**.
- **Hecho**: las comisiones de una venta reembolsada no se devuelven ("The original transaction fees aren't returned to you").

### 6. Vendedor en Colombia

Fuentes: `/docs/merchant-of-record/supported-countries.md`, `/docs/features/finance/payouts.md`, `/docs/features/finance/accounts.md`, `/docs/merchant-of-record/account-reviews.md`, `/docs/merchant-of-record/review-checklist.md`.

- **Hecho**: Colombia está en la lista de países de pago ("South America | Argentina, Bolivia, Chile, Colombia, ..."). Polar paga con Stripe Connect Express, a personas y a empresas "if Stripe Connect Express supports individuals in your country". Que Stripe acepte **personas naturales** en Colombia no está confirmado en la página: se comprueba al abrir la cuenta.
- **Hecho**: "Stripe Connect requires the bank account to be in the same country as the business and to use that country's local currency." Hace falta una cuenta bancaria colombiana en pesos; una cuenta virtual en dólares probablemente no sirve (inferencia).
- **Hecho**: verificación: el dueño pasa "Stripe Identity verification" (documento de identidad y selfi); Stripe pide identidad, datos del negocio si lo hay y la cuenta bancaria. Revisión automática de la organización: "one to two minutes"; si hace falta, revisión humana en uno o dos días hábiles. Correo de soporte verificado y sitio web `https://` obligatorios, descripción de al menos 30 caracteres.
- **Hecho**: el dinero se retira a mano, una vez cada 24 horas, tarda "4 to 7 business days"; saldo mínimo 10 USD (tabla por moneda: COP, 50 USD según el resumen); las ventas nuevas quedan retenidas 7 días antes de entrar al saldo disponible (organizaciones creadas desde el 2026-05-12).
- **Hecho**: costes de retirar: 0,25 % + 0,25 USD por retiro; entre 0 % y 1,25 % por transferencia internacional según el país de la cuenta (el de Colombia: abierto); 2 USD por cuenta de pago activa si no hubo ningún retiro en los 30 días anteriores. Los saldos se guardan en USD y los pagos en otras monedas se convierten al cambio del momento; el margen de cambio de Polar: abierto. El banco colombiano puede cobrar además por su cuenta.

### 7. Comisiones y lo que llega de 3,99, 5 y 10 USD

Fuente: `/docs/merchant-of-record/fees` ("Polar charges a fee on each transaction, at your plan's rate"). La página `polar.sh/pricing` devolvió 404 en la consulta.

- **Hecho**: plan Starter (gratis al mes): 5 % + 0,50 USD por transacción; Pro (20 USD al mes) 3,8 % + 0,40; Growth (100 USD) 3,6 % + 0,35; Scale (400 USD) 3,4 % + 0,30. Las organizaciones creadas desde el 2026-05-27 empiezan en Starter; las anteriores ("Early Member") pagan 4 % + 0,40. Más 1,5 % si la tarjeta es de fuera de EE. UU. La comisión se calcula sobre el total que paga el cliente, impuestos incluidos.
- **Cálculo** (plan Starter, sin impuestos, sin disputa, sin coste de retiro ni de cambio; las fracciones se redondean al centavo):

| Pago | Tarjeta de EE. UU. | Tarjeta de fuera (+1,5 %) |
|---:|---|---|
| 3,99 | comisión 0,70, llegan **3,29** (82 %) | comisión 0,76, llegan **3,23** (81 %) |
| 5,00 | comisión 0,75, llegan **4,25** (85 %) | comisión 0,83, llegan **4,18** (84 %) |
| 10,00 | comisión 1,00, llegan **9,00** (90 %) | comisión 1,15, llegan **8,85** (89 %) |

- **Consecuencia**: la parte fija de 0,50 pesa mucho a 3,99. Retirar un solo pago de 3,99 no es posible (mínimo 10 USD); si se retira 10 USD tras 30 días sin retiros, los costes del retiro son ~2,28 USD (0,25 % + 0,25 + 2) y llegan ~7,73 USD. A lo que Polar descuenta hay que sumar el impuesto sobre la renta de Colombia y lo que cobre el banco.
- Los precios de Polar cambian: volver a mirar `fees` antes de fijar el presupuesto final.

### 8. Política de uso

Fuentes: `https://polar.sh/legal/acceptable-use-policy` (vigente desde 2026-10-01), `https://polar.sh/legal/master-services-terms` (actualizado 2026-03-25), `/docs/merchant-of-record/account-reviews.md`, `/docs/merchant-of-record/review-checklist.md`.

A favor:

- **Hecho**: "Polar serves software companies (including B2B SaaS, Consumer Software, and Games)"; "Software & SaaS" figura entre lo aceptable.
- **Hecho**: no hay un artículo que nombre extensiones de navegador, agentes locales, ejecutar comandos en el equipo ni automatizar chats de terceros.

En contra o dudoso (lo que un revisor podría invocar; Polar interpreta la lista "in its sole discretion" y dice que "is not exhaustive"):

- Artículo 18: "Services to circumvent the rules, paywalls or terms of other services". Agent Helper opera la página de ChatGPT o Gemini en la cuenta de la propia persona; si las condiciones de esos sitios lo prohíben, un revisor podría leerlo así (B2 del roadmap; TASK-086 lo analiza).
- Artículo 5: producto que "infringes upon, or enables the infringement of, the intellectual property rights of another party"; artículo 6: "enables unauthorized access to data belonging to another party". El producto actúa con la sesión del propio usuario; el riesgo es de interpretación.
- "AI Content Generation tools (text, image, video, voice)" es una categoría restringida que "requires closer review" y puede no aceptarse. Agent Helper no genera contenido por sí mismo, pero está al lado de la categoría.
- Artículo 3: "involves fraudulent, deceptive, unfair, abusive or predatory practices". La descripción del producto y la tienda deben contarlo como es (ADR-0045: no se oculta nada); los términos exigen información "clear and accurate" (9.2, 9.4, 11.1(i)) y que no se oculte información al comprador (11.1(xii)).

Revisión previa:

- **Hecho**: "Your organization is checked against the AUP when you submit it for review, before you can accept payments." La revisión es por organización y mira los productos creados: "Create at least one product that isn't archived. This is what your customers buy, and what we review against our Acceptable Use Policy." Resultados: aprobado, revisión adicional por una persona o acceso a pagos denegado, con una apelación por revisión. No hay una lista previa de productos admitidos.
- **Hecho**: "Changing your products can also trigger a review": cambiar la descripción después de aprobado puede reabrirla.
- **Hecho, consecuencias de incumplir**: Polar "offboards" la organización, bloquea pagos y retiene los retiros pendientes; puede retener saldo hasta nueve meses tras terminar (18.4) y retrasar pagos hasta 120 días (7.2).
- **Hecho**: el vendedor responde del soporte posventa del producto: Polar atiende solo lo transaccional, reembolsos incluidos (6.1). Sin promesa de mantenimiento no cambia esa responsabilidad: hay que dejar un correo de soporte verificado.
- **Hecho**: promesa de calidad: el producto debe estar "free from defects and fit for any purpose agreed between you and Buyer" (11.1(vi)). Una redacción de la tienda que prometa menos de lo que hace es lo seguro.

Edad mínima del vendedor: abierto (ninguna página la fija).

### 9. Recuperación de la clave

Fuentes: `/docs/features/customer-portal/navigate-customers`, `/docs/features/benefits/license-keys`.

- **Hecho**: portal en `https://polar.sh/<slug-de-la-organización>/portal`: la persona escribe el correo con que compró y Polar le manda un código de 6 dígitos válido 30 minutos; dentro ve y copia su clave. Sandbox: `https://sandbox.polar.sh/<slug>/portal`.
- **Hecho**: desde el portal también puede rotar la clave.
- **Abierto**: un flujo de soporte "perdí el correo" no está en estas páginas.
- **Consecuencia**: la dirección de recuperación que el motor guarda y el panel enlaza (ADR-0046) es esa URL del portal. Hace falta fijar el `slug` de la organización antes de TASK-077.

### 10. Idiomas y monedas del checkout

Fuentes: `/docs/features/checkout/localization.md`, `/docs/features/checkout/payment-methods.md`.

- **Hecho**: idiomas del checkout: en (por defecto), zh-TW, nl, fr, de, hu, it, ja, ko, pl, pt (brasileño), pt-PT, es, sv y tr. Los cuatro de ADR-0048 están. Prioridad: parámetro `?locale=`, luego el idioma de la sesión, luego `Accept-Language`. **La localización está "en vista previa" y apagada por defecto**: se activa en Ajustes → Preview Features. La extensión puede abrir el checkout con `?locale=<idioma del panel>`.
- **Hecho**: la moneda se elige según la ubicación del cliente, con la moneda por defecto como respaldo. La lista completa de monedas de presentación: abierto; la tabla de mínimos incluye USD, EUR, GBP, COP y otras ("Other currencies: 50 minor units").
- **Inferencia por confirmar en el sandbox**: con precio de "paga lo que quieras" y mínimo en USD, si un cliente en otra moneda ve un mínimo equivalente o uno distinto, y si 3,99 USD queda como valor por defecto en esas monedas.

### 11. Cerrar compras manteniendo las claves

Fuente: `/docs/features/products.md`, "Archive a product".

- **Hecho**: "Archive a product to stop selling it. It disappears from new checkouts and its Checkout Links are archived too. Existing customers keep their benefits and subscriptions keep renewing." Se desarchiva para volver a vender.
- **Abierto**: el texto no dice expresamente que la validación de claves siga funcionando con el producto archivado. Lo que decide si una clave valida es su estado; archivar no figura entre lo que lo cambia (inferencia razonable, no una afirmación). Probar en el sandbox: crear una compra, archivar y validar.
- Sin esa garantía, ADR-0045 punto 9 pasa de "se podrá" a "se comprobará".

## Preguntas para el soporte de Polar (para que Juan Diego las envíe)

Sin datos personales; en inglés, porque es el idioma de Polar:

> Hello. I plan to sell a one-time license for an independent software project on Polar, as a Pay What You Want product with a $3.99 minimum and a License Keys benefit with no expiry and no activation limit. Before I create the product, I would like to confirm a few things.
>
> 1. What the product is, so you can tell me whether it fits your Acceptable Use Policy: a Chrome extension plus a small local program. The extension lets a person use ChatGPT, Gemini or similar AI chat sites they already have an account with, from a side panel, and the local program lets that chat read and edit files and run terminal commands on the person's own computer, only after the person approves each action. It does not scrape other people's data, it does not generate content itself, and it does not use the chat sites' private APIs or share accounts: everything happens in the buyer's own browser and computer. Is this type of product accepted? Is there anything in the description I should word differently?
> 2. If I archive the product to stop new sales, do license keys already issued keep validating through `POST /v1/customer-portal/license-keys/validate`?
> 3. Is Pay What You Want with a USD minimum fully supported together with a License Keys benefit? How is the minimum shown to customers paying in other currencies?
> 4. Can an individual (not a registered company) in Colombia complete seller verification and payouts? Is a Colombian bank account in pesos required?
> 5. If a buyer loses the email address they bought with, is there a recovery path other than the customer portal login?
> 6. Is there any rate limit or usage expectation for the public validate endpoint when called once per installation, from the buyer's own computer?

## Preguntas abiertas

- Si el revisor de Polar acepta el producto (se sabe solo al enviar la organización a revisión, TASK-075, o por soporte).
- IVA y retención en Colombia sobre lo que Polar paga (asesoría contable; no lo resuelve Polar).
- Si Stripe Connect Express abre cuenta a una persona natural colombiana sin empresa.
- Coste de la transferencia internacional a Colombia y margen de cambio.
- Valor por defecto del importe sugerido (`preset_amount`) y forma de mostrar el mínimo en otras monedas.
- Si archivar el producto deja intacta la validación.
- Cómo se ve el correo de compra (si trae la clave o solo el enlace al portal).

## Qué cambia en las decisiones

- ADR-0046: no se "activa" (el beneficio no tiene límite de activaciones y activar da 403); el motor solo valida con `organization_id` y `benefit_id`, sin token; todos los fallos de clave son un 404 indistinguible; la dirección de recuperación es el portal.
- ADR-0045: tabla de hechos al día; comisiones reales y presupuesto del punto 8.
- TASK-075 prueba en el sandbox lo que aquí es inferencia (archivar, PWYW con claves, `preset_amount`, moneda).
- TASK-077 se escribe con validación directa, sin activación.
