# Prueba en limpio del instalador de Windows (TASK-046, cierra en TASK-085)

Comprueba que una persona con un Windows normal puede instalar, usar, actualizar y desinstalar Agent Helper sin permisos de administrador y sin tocar ninguna protección del sistema (ADR-0047, ADR-0052). La hace Juan Diego. Duración: unos 45 minutos, más la preparación del equipo limpio.

**Reglas de la prueba:** nada de PowerShell para instalar, nada de desactivar SmartScreen, Smart App Control ni Defender, y nada de "Desbloquear" en las propiedades del archivo. Si algo solo funciona así, se anota como fallo y se para.

El equipo de desarrollo **no sirve** para esta prueba: tiene el modo de desarrollador activado (permite crear enlaces simbólicos sin ser administrador), Inno Setup, Go y Node instalados, y el host de desarrollo registrado.

## 1. Preparar un equipo limpio

Hace falta un Windows 11 x64 que nunca haya tenido Agent Helper. Una de estas, por orden de preferencia:

1. **Máquina virtual de Windows 11** (Hyper-V con "Crear una máquina virtual rápidamente", o VirtualBox con una imagen de evaluación de Microsoft). Pasa el asistente inicial con una cuenta local, **sin** activar el modo de desarrollador, e instala Google Chrome desde google.com/chrome.
2. **Un usuario estándar nuevo** en un Windows que ya tengas (Configuración → Cuentas → Otros usuarios), si la máquina virtual no es posible. Es menos limpio: anótalo en el resultado.

Anota: versión de Windows (`winver`), máquina virtual o usuario nuevo, si el usuario es administrador y si Smart App Control está activado (Seguridad de Windows → Control de aplicaciones y explorador → Smart App Control).

## 2. Preparar los archivos (en el equipo de desarrollo)

En el repositorio:

```
powershell -ExecutionPolicy Bypass -File scripts\build-windows-setup.ps1 -Version 0.1.0-limpio.1 -Out dist\limpio-1
powershell -ExecutionPolicy Bypass -File scripts\build-windows-setup.ps1 -Version 0.1.0-limpio.2 -Out dist\limpio-2
```

El primero es la instalación; el segundo, la actualización. Hace falta también la carpeta `extension/agent-helper` del repositorio (mientras la extensión no esté en la tienda se carga en modo de desarrollador; el instalador de desarrollo autoriza justo esa extensión). Comprímela en un `.zip`.

Para que los archivos lleguen al equipo limpio **descargados con Chrome** (así llevan la marca de internet, como le llegarían a cualquiera): súbelos a un sitio tuyo (Google Drive personal, un correo a ti mismo) y descárgalos desde Chrome en el equipo limpio. No los pases por una carpeta compartida de la máquina virtual ni por USB: llegarían sin la marca y la prueba no valdría.

## 3. Instalar

En el equipo limpio, con Chrome:

1. Descarga `agent-helper-windows-amd64-setup.exe` de la versión 1.
   - **Anota** si Chrome avisa de que el archivo "no se descarga habitualmente" y qué hay que pulsar para conservarlo.
2. Ábrelo desde la barra de descargas de Chrome.
   - **Anota el texto exacto** del aviso de SmartScreen ("Windows protegió su PC") y qué botones ofrece. El camino correcto es "Más información" → "Ejecutar de todas formas".
   - Si Smart App Control lo bloquea sin ofrecer salida, **para la prueba y anótalo**: es un bloqueante del lanzamiento (ADR-0047).
3. Sigue el instalador.
   - **Anota** en qué idioma sale, si pide permisos de administrador (no debería) y dónde dice que instala.
4. Al terminar, mira en Configuración → Aplicaciones → Aplicaciones instaladas.
   - **Anota** si aparece "Agent Helper" con su versión.

## 4. Chrome habla con el motor

1. Descomprime el `.zip` de la extensión (descargado también con Chrome) en tu carpeta personal.
2. En Chrome: `chrome://extensions` → activa "Modo de desarrollador" → "Cargar descomprimida" → elige la carpeta `agent-helper`.
3. Abre chatgpt.com (o gemini.google.com) y el panel de Agent Helper.
   - **Anota** si el panel muestra la guía de primer uso o el asistente de instalación. Si sale el asistente, anota qué caso dice.
4. En Ajustes → Ayuda: anota la versión del motor (debe ser `0.1.0-limpio.1-dev`) y espera a que Python y Node.js digan que están listos (descargan unos 100 MB).
   - **Anota** cuánto tardan y si alguno falla (con el mensaje). Si Defender avisa de algo durante la descarga, anota el texto.

## 5. Una tarea con el Python incluido

1. Sigue la guía de primer uso hasta la tarea de ejemplo (crea `Agent Helper\Práctica` en tu carpeta personal con `notas-reunion.txt` y `gastos-noviembre.csv`) y déjala terminar.
2. En ese mismo chat, pide: *"Con Python, crea gastos.xlsx con el total por categoría de gastos-noviembre.csv."*
   - **Anota** si la tarea termina, si el archivo se abre en Excel y si algún comando falló.
3. Pide: *"Dime qué shell usas y la versión de Windows."*
   - **Anota** si responde PowerShell y la versión correcta (viene de la descripción del equipo, TASK-042).

## 6. Carpetas, papelera y deshacer

1. Crea un chat nuevo y elige como carpeta una de **Documentos** (crea una de prueba con un archivo de texto y una subcarpeta).
2. Pide: *"Lee el archivo de texto, dime cuántas líneas tiene y borra la subcarpeta."*
   - **Anota** si Windows muestra algún aviso de acceso a carpetas (con acceso controlado a carpetas activado, Defender puede pedir permiso: anota el texto).
   - **Anota** si la subcarpeta acaba en la Papelera de reciclaje.
3. En el panel, deshaz la tarea.
   - **Anota** si la subcarpeta vuelve. **Sin modo de desarrollador, un enlace simbólico dentro de la carpeta no se puede copiar**: si la prueba incluye uno, el panel debe decir que esa parte no se puede deshacer, no fallar (TASK-038).

## 7. Actualizar

1. Descarga e instala el instalador de la versión 2 igual que el primero, **con Chrome abierto y el panel a la vista**.
   - **Anota** si SmartScreen vuelve a bloquearlo y si el instalador se queja de que algo está en uso (no debería: cierra el motor él mismo).
2. Vuelve al panel. En Ayuda, la versión del motor debe pasar a `0.1.0-limpio.2-dev` (como mucho tras terminar una tarea en marcha).
   - **Anota** si los chats, los ajustes y la prueba gratuita siguen igual.

## 8. Desinstalar

1. Configuración → Aplicaciones → Aplicaciones instaladas → Agent Helper → Desinstalar.
   - **Anota** el texto de la pregunta sobre borrar los datos y qué opción viene marcada (debe ser "No").
2. Elige **No** (conservar los datos).
   - **Anota** si el panel pasa al asistente de instalación ("no instalado").
3. Vuelve a instalar la versión 2 y comprueba que los chats siguen ahí.
4. Desinstala otra vez y ahora **sí** borra los datos.
   - **Anota** si al volver a instalar el panel arranca como la primera vez (guía de primer uso) y si la prueba gratuita vuelve a empezar.
5. Quita la extensión en `chrome://extensions`.

## 9. Resultado

Copia esta tabla en `docs/validacion/resultados/windows-limpio-<fecha>.md` (sin rutas de tu equipo ni capturas con datos personales) y avisa a Claude:

| Paso | Resultado | Texto o detalle |
|---|---|---|
| Equipo (VM o usuario, versión, administrador, Smart App Control) | | |
| Aviso de Chrome al descargar | | |
| Aviso de SmartScreen y botones | | |
| Instalador: idioma, administrador, destino | | |
| Aparece en "Aplicaciones instaladas" | | |
| Panel conecta con el motor | | |
| Python y Node listos (tiempo) | | |
| Tarea con Python termina | | |
| Shell y versión que dice la IA | | |
| Avisos de Defender o de carpetas | | |
| Borrado a la Papelera y deshacer | | |
| Actualizar: aviso, versión nueva, datos | | |
| Desinstalar conservando datos | | |
| Desinstalar borrando datos | | |
| ¿Lo haría alguien no técnico? Dónde se atascaría | | |

Con eso Claude escribe el veredicto y cierra lo que falta de TASK-046 y TASK-085.
