# WhatsApp MCP

MCP local para WhatsApp con acceso por chat y envíos desactivados por defecto.

[English](README.md) · [Estado de validación](docs/readiness.md)

[chat-webhook](chat-webhook/README.es.md) añade middlewares genéricos de request,
resultado y response. Cada aplicación configura sus handlers, cola, deduplicación
y formato de respuesta. Consulta la [guía de integración](docs/automation.md).

El piloto manual en Linux/WSL pasó la vinculación, búsqueda de mensajes, descarga
de una foto, persistencia tras reinicios y revocación de acceso con un grupo
personal de un único participante. Se recomienda el uso inicial de solo lectura
en los chats personales autorizados, dentro de ese alcance. El uso prolongado
y los envíos conservan sus [comprobaciones pendientes](docs/readiness.md).

## Preparación

Requiere uv 0.13.13+, Python 3.11+, compilador C y Go 1.26+ con descarga automática
del toolchain fijado a 1.27.5.

```sh
git clone --branch hardening/personal-use https://github.com/demarchenac/whatsapp-mcp.git
cd whatsapp-mcp
make setup
make verify
make build
cd whatsapp-bridge
./bridge --init
```

El último comando crea la configuración privada y muestra su ubicación, sin
conectar WhatsApp. Edita `allowed_chats` para incluir solo tu número con prefijo
internacional; conserva `enable_send:false`. Una lista vacía bloquea todos los chats.

```json
{
  "allowed_chats": ["TU_NUMERO_CON_PREFIJO_DE_PAIS"],
  "allowed_lists": [],
  "send_allowed_chats": [],
  "enable_send": false,
  "port": 8080
}
```

```sh
./bridge --check
./bridge
```

Escanea el QR vigente desde WhatsApp → Dispositivos vinculados. La API escucha
solo en `127.0.0.1` y usa un token privado generado automáticamente. No copies
ese token al cliente MCP ni lo subas a GitHub.

Configura un cliente MCP stdio con `uv --directory /ruta/whatsapp-mcp/whatsapp-mcp-server
run --locked --no-dev main.py`. Si personalizas `WHATSAPP_STORE_DIR`, ambos procesos
deben recibir la misma ruta.

El agente puede consultar estado, chats permitidos, mensajes y contexto; también
esperar mensajes nuevos y descargar medios autorizados. No puede ampliar su
propia lista de acceso. Las búsquedas devuelven objetos JSON, por ejemplo:
`list_messages({"filters":{"query":"recibo","limit":10}})`.

## Envíos

Actívalos únicamente después del piloto de lectura, siguiendo las
[comprobaciones con cuenta real](docs/readiness.md). Cambiar `enable_send:true`
requiere reiniciar ambos procesos. Los archivos deben estar en `outbox/` dentro
del directorio privado y pesar como máximo 32 MiB. Las notas de voz deben ser
Ogg Opus; la conversión automática se eliminó.

`allowed_chats` autoriza lectura y almacenamiento; `send_allowed_chats` autoriza
envíos únicamente a un subconjunto de esos chats. Una lista de envío vacía bloquea
todos los envíos, incluso con `enable_send:true`. En configuraciones anteriores,
omitir ese campo o usar `null` conserva el alcance de envío de `allowed_chats`.
Configura una lista explícita antes de ampliar la lectura. La API, el MCP y el
adaptador verifican estos permisos por destinatario.

`make verify` ejecuta pruebas unitarias, regresiones e integración entre el bridge
Go y un cliente MCP real con datos sintéticos. También revisa estilo, compilación
y dependencias. No vincula cuentas ni envía mensajes reales.

## Listas e historial

El administrador puede configurar `allowed_lists:["Familia"]` con el nombre exacto
de una lista personal y reiniciar el bridge. La comparación ignora mayúsculas y
espacios exteriores. Sus miembros adquieren lectura; la pertenencia no habilita
envíos. Los destinatarios de envío siguen sujetos a la política explícita de chats.

`list_chat_lists` y `get_chat_list` consultan las listas autorizadas y sus miembros.
`sync_chat_lists` actualiza los metadatos; no cambia permisos. `fetch_chat_history`
solicita una página de hasta 50 mensajes anteriores y distingue `imported`,
`no_reference`, `phone_unavailable` y `no_older_messages`.

Al consultar un chat concreto sin mensajes locales, `get_chat` y `list_messages`
intentan esa recuperación automáticamente. Utilizan una referencia real de los
metadatos sincronizados cuando no hay mensajes archivados. Las búsquedas globales
no disparan recuperaciones masivas. El CLI de backfill también usa esta alternativa.

Las referencias pueden ser anteriores al último mensaje del teléfono; recibir
una página no demuestra que todo el historial esté sincronizado. Quitar un miembro,
eliminar una lista o cambiarle el nombre revoca el acceso sin borrar el archivo.
Tras cada reinicio, la lectura de listas requiere una sincronización nueva exitosa.
Actualiza y reinicia el bridge y el MCP para cargar las herramientas nuevas.

Los datos y la sesión quedan fuera del repositorio. Consulta los
[límites y criterios de uso](docs/readiness.md) antes de vincular tu cuenta.
