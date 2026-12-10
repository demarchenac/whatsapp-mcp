# Conectar WhatsApp con las investigaciones de T3

Esta integración funciona en Linux/WSL. Necesita el puente de WhatsApp conectado
y T3 activo. Los mensajes y resultados se guardan localmente; los enlaces repetidos
conservan su asociación con el mismo hilo.

1. Sigue el [setup del puente](../../../README.es.md). Vincula tu cuenta y autoriza
   un único grupo personal. Verifica la lectura antes de activar `enable_send:true`.
   Para recuperar enlaces anteriores, usa el [backfill del puente](../../../docs/automation.md).
2. En este directorio, ejecuta `uv sync`. Crea o selecciona en T3 un proyecto cuya
   raíz sea la ruta absoluta de `integrations/research-hub`.
3. Crea en T3 una automatización de tipo webhook, con sesión nueva por ejecución,
   usando como prompt el valor que imprime este comando:

   ```sh
   uv run python -c 'from rh.inbox.prompts import COORDINATOR_PROMPT; print(COORDINATOR_PROMPT)'
   ```

4. Guarda su URL privada y las rutas de tu instalación en
   `~/.config/research-hub/whatsapp-inbox.json`, con permisos `0600`, siguiendo el
   [esquema de configuración](whatsapp-inbox.md#configuración-privada). El valor
   `hub_root` debe apuntar a la raíz de este proyecto. Usa el JID del grupo
   autorizado, el mismo `bridge_store` del puente, y tu fecha inicial de lectura.
5. Con el puente activo, ejecuta `uv run rh inbox scan`, revisa `uv run rh inbox
   status` y arranca `uv run rh inbox run`. Envía un enlace al grupo. El servicio
   despertará al coordinador de T3 para crear o reutilizar su hilo; el investigador
   encolará una respuesta breve mediante `inbox complete`.

El token del puente se lee desde su archivo privado; no va en la configuración
del cliente MCP ni en el webhook. Los trabajos se procesan uno por uno. Los envíos
con resultado incierto se retienen para verificar su ID antes de reintentarlos.

## Servicios de usuario opcionales

Las [plantillas de systemd](../ops/systemd/) permiten mantener ambos procesos
supervisados. Crea `~/.config/research-hub/services.env`, con permisos `0600`:

```sh
WHATSAPP_BRIDGE_BINARY=/ruta/whatsapp-mcp/whatsapp-bridge/bridge
WHATSAPP_STORE_DIR=/ruta/privada/whatsapp
RESEARCH_HUB_PYTHON=/ruta/whatsapp-mcp/integrations/research-hub/.venv/bin/python
RH_ROOT=/ruta/whatsapp-mcp/integrations/research-hub
```

Sustituye las rutas por las tuyas. Después:

```sh
mkdir -p ~/.config/systemd/user ~/.local/state/research-hub
cp ops/systemd/*.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now whatsapp-research-bridge.service research-hub-inbox.service
```

La máquina, WSL y T3 deben estar activos. Consulta la
[referencia operativa](whatsapp-inbox.md#operación) para los comandos de la cola.
Las investigaciones y el estado de ejecución están excluidos de Git.
