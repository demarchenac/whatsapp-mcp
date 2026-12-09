"""Contract probe launched by the Go HTTP/MCP integration test."""

import asyncio
import json
import os
import sys
from pathlib import Path

from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client


async def probe():
    server = Path(__file__).parents[1] / "main.py"
    parameters = StdioServerParameters(command=sys.executable, args=[str(server)], env=dict(os.environ))
    async with stdio_client(parameters) as (reader, writer):
        async with ClientSession(reader, writer) as session:
            await session.initialize()
            tools = await session.list_tools()
            names = {tool.name for tool in tools.tools}
            assert "send_message" not in names
            assert "monitor_chat" not in names
            status = await session.call_tool("get_status", {})
            assert not status.isError
            result = await session.call_tool("list_messages", {})
            assert not result.isError, result
            rendered = json.dumps(result.model_dump())
            assert "synthetic-alpha" in rendered, rendered
            assert "private-beta" not in rendered, rendered
            denied = await session.call_tool("list_messages", {"filters": {"chat_jid": "15550000002@s.whatsapp.net"}})
            assert not denied.isError
            assert "private-beta" not in json.dumps(denied.model_dump())
            unavailable = await session.call_tool(
                "send_message", {"recipient": "15550000001", "message": "must never send"}
            )
            assert unavailable.isError
    print("MCP contract: authenticated bridge, historical scope, read-only tools PASS")


asyncio.run(asyncio.wait_for(probe(), timeout=25))
