# Prueba en limpio del instalador de macOS (TASK-079)

Decide si macOS sale en el lanzamiento (ADR-0047, punto 7; ADR-0051). La hace Juan Diego. Duración: unos 45 minutos, más la preparación del equipo limpio.

**Reglas de la prueba:** nada de Terminal para instalar, nada de desactivar Gatekeeper, SIP ni otra protección, y nada de `xattr`. Si algo solo funciona así, se anota como fallo y se para.

## 1. Preparar un equipo limpio

Hace falta un macOS de Apple Silicon que nunca haya tenido Agent Helper, herramientas de desarrollo ni excepciones de Gatekeeper. Nunca el portátil del trabajo. Una de estas, por orden de preferencia:

1. **Máquina virtual de macOS** en tu Mac personal con una app gratuita (UTM o VirtualBuddy, que usan la virtualización de Apple). Instala la versión de macOS más reciente que ofrezca, crea el usuario y pasa el asistente inicial sin iniciar sesión con tu Apple ID. Instala Google Chrome desde google.com/chrome.
2. **Un usuario nuevo** en tu Mac personal (Ajustes del Sistema → Usuarios y grupos → Añadir usuario, tipo *Estándar*, no administrador). Es menos limpio (comparte Chrome y lo que haya en `/Applications`), pero vale si la máquina virtual no es posible. Anótalo en el resultado.

Anota: versión de macOS, máquina virtual o usuario nuevo, y si el usuario es administrador.

## 2. Preparar los archivos (en tu equipo de desarrollo)

En el repositorio:

```
scripts/build-macos-pkg.sh --version 0.1.0-limpio.1 --out dist/limpio-1
scripts/build-macos-pkg.sh --version 0.1.0-limpio.2 --out dist/limpio-2
scripts/build-tester-kit.sh
```

El primero es la instalación; el segundo, la actualización. Del kit solo se usa la carpeta `extension/` (mientras la extensión no esté en la tienda, se carga en modo de desarrollador; el paquete de desarrollo autoriza justo esa extensión).

Para que los archivos lleguen al equipo limpio **descargados con Chrome** (así llevan la marca de cuarentena, como le llegarían a cualquiera): súbelos a un sitio tuyo (Google Drive personal, un correo a ti mismo) y descárgalos desde Chrome en el equipo limpio. No los pases por una carpeta compartida de la máquina virtual ni por AirDrop: llegarían sin la marca y la prueba no valdría.

## 3. Instalar

En el equipo limpio, con Chrome:

1. Descarga `agent-helper-darwin-arm64.pkg` de la versión 1.
2. Ábrelo desde la barra de descargas de Chrome (o con doble clic en Descargas).
   - **Anota el texto exacto** del aviso de macOS y qué botones ofrece.
3. Ve a Ajustes del Sistema → Privacidad y seguridad, baja hasta Seguridad y busca el aviso sobre el paquete.
   - **Anota** si aparece "Abrir igualmente" (u otro botón), y si pide la contraseña o Touch ID.
4. Sigue el Instalador.
   - **Anota** en qué idioma salen la bienvenida y la página final, si aparece la pantalla de "Seleccionar destino" (debería instalar solo para ti) y si pide contraseña de administrador (no debería).
   - **Anota** si aparece algún aviso de "elemento en segundo plano añadido".
5. Al terminar: ¿dice que la instalación fue correcta?

## 4. Chrome habla con el motor

1. Descomprime la carpeta `extension` del kit (descargada también con Chrome) en tu carpeta personal.
2. En Chrome: `chrome://extensions` → activa "Modo de desarrollador" → "Cargar extensión sin empaquetar" → elige esa carpeta.
3. Abre chatgpt.com (o gemini.google.com) y el panel de Agent Helper.
   - **Anota** si el panel muestra la guía de primer uso o el asistente de instalación. Si sale el asistente, anota qué caso dice.
4. En Ajustes → Ayuda: anota la versión del motor (debe ser `0.1.0-limpio.1-dev`) y espera a que Python y Node.js digan que están listos (descargan unos 100 MB).
   - **Anota** cuánto tardan y si alguno falla (con el mensaje).

## 5. Una tarea con el Python incluido

1. Sigue la guía de primer uso hasta la tarea de ejemplo (crea `~/Agent Helper/Práctica` con `notas-reunion.txt` y `gastos-noviembre.csv`) y déjala terminar.
2. En ese mismo chat, pide: *"Con Python, crea gastos.xlsx con el total por categoría de gastos-noviembre.csv."*
   - **Anota** si la tarea termina, si el archivo se abre en Numbers o Excel y si algún comando falló con "Killed: 9" o un aviso de macOS.

## 6. Permisos de carpetas

1. Crea un chat nuevo y elige como carpeta una de **Documentos** (crea una de prueba con un archivo de texto).
2. Pide: *"Lee el archivo de texto y dime cuántas líneas tiene."*
   - **Anota** el texto exacto del aviso de macOS (¿nombra a `agentd`?) y qué pasa al permitirlo.

## 7. Actualizar

1. Descarga e instala el `.pkg` de la versión 2 igual que el primero (con Chrome abierto).
   - **Anota** si macOS vuelve a bloquearlo y hay que repetir "Abrir igualmente".
2. Vuelve al panel. En Ayuda, la versión del motor debe pasar a `0.1.0-limpio.2-dev` (como mucho tras terminar una tarea en marcha).
   - **Anota** si los chats, los ajustes y la prueba gratuita siguen igual.
3. Repite el paso 6 en la misma carpeta de Documentos.
   - **Anota** si macOS vuelve a pedir el permiso.

## 8. Desinstalar

Esto sí usa Terminal (es lo que dirá la documentación):

```
bash ~/Library/Application\ Support/AgentHelper/uninstall.sh
```

- **Anota** el mensaje. El panel debe pasar al asistente de instalación ("no instalado").
- Opcional: vuelve a instalar la versión 2 y comprueba que los chats siguen ahí. Después, `uninstall.sh --delete-data` y quita la extensión en `chrome://extensions`.

## 9. Resultado

Copia esta tabla en `docs/validacion/resultados/macos-pkg-limpio-<fecha>.md` (sin rutas de tu equipo ni capturas con datos personales) y avisa a Claude:

| Paso | Resultado | Texto o detalle |
|---|---|---|
| Equipo (VM o usuario, macOS, administrador) | | |
| Aviso al abrir el .pkg | | |
| "Abrir igualmente" en Privacidad y seguridad | | |
| Instalador: idioma, destino, contraseña | | |
| Aviso de elemento en segundo plano | | |
| Panel conecta con el motor | | |
| Python y Node listos (tiempo) | | |
| Tarea con Python termina | | |
| Permiso de Documentos (a nombre de quién) | | |
| Actualizar: aviso, versión nueva, datos | | |
| Permiso tras actualizar | | |
| Desinstalar | | |
| ¿Lo haría alguien no técnico? Dónde se atascaría | | |

Con eso Claude escribe el veredicto en ADR-0051 y cierra TASK-079.
