# chat-webhook

## Mensajes citados

`ChatRequest.replyTo` contiene el ID del mensaje citado. El formateador o un
middleware de respuesta puede devolver `{ text, replyTo: request.id }` para citar
el mensaje entrante. Cada aplicación decide cómo asociarlo con una conversación;
la cola y la deduplicación no imponen esa política.

El adaptador de WhatsApp lee `reply_to_id` del archivo actualizado y mantiene la
compatibilidad de lectura con archivos anteriores. El puente actualizado exige
que el mensaje citado exista dentro del chat de destino permitido. El argumento
opcional de `send_message` y el campo HTTP se llaman `reply_to_id`. Los envíos
citados admiten texto. La reconciliación comprueba también la cita antes de
confirmar un envío incierto.

Capa genérica de middlewares inspirada en Express:

**request → handler → resultado → formato → response → canal**

Cada aplicación define qué hace el trabajo y cómo responde. El núcleo no impone
temas, archivos de resultados, prompts ni un proveedor de agentes.

- `.use(plugin)` registra extensiones; `.useRequest`, `.useResult` y `.useResponse`
  permiten escribir handlers para cada etapa con `await next()`.
- `queue()` difiere el trabajo; `runNext()` lo reclama con una concesión temporal.
- `dedupe(key)` define la identidad de negocio. Puede ser una URL, mensaje u otra
  clave. El registro y encolado se confirman en la misma transacción.
- `ignoreReplies()` evita realimentar las respuestas del propio sistema.
- `chunkReplies()` permite dividir respuestas según el canal.
- El handler puede responder de inmediato o devolver un trabajo pendiente. El
  callback posterior pasa por el mismo pipeline de resultado y respuesta.
- Cada callback tiene un token limitado a su trabajo. Las respuestas conservan
  el chat original y vuelven a comprobar los permisos del canal.

Hay un almacén en memoria y otro SQLite, además de un adaptador para el puente
WhatsApp. Los workers son externos y reciben una clave de idempotencia estable.
Un envío incierto se reconcilia por su identidad; no se repite a ciegas.

```sh
pnpm install --frozen-lockfile
pnpm verify
```

Se distribuye como código del repositorio. Después de compilar, otra aplicación
puede añadirlo con `pnpm add /ruta/absoluta/whatsapp-mcp/chat-webhook`.

El [ejemplo de WhatsApp](examples/whatsapp.ts) conecta un webhook configurable.
Requiere Node 24+, pnpm y el puente de WhatsApp ya vinculado. Configura las rutas
privadas y `WORKER_URL` antes de ejecutarlo con `pnpm example:whatsapp`.

Consulta el [contrato y ejemplo de uso](README.md) y la
[receta opcional para T3](../docs/adapters/t3.md).
