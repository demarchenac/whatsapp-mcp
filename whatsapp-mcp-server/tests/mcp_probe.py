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
            assert {"list_chat_lists", "get_chat_list", "sync_chat_lists", "fetch_chat_history"} <= names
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
            lists = await session.call_tool("list_chat_lists", {})
            assert not lists.isError and "test list" in json.dumps(lists.model_dump())
            members = await session.call_tool("get_chat_list", {"name": "Test List"})
            assert not members.isError and "15550000003" in json.dumps(members.model_dump())
            recovered = await session.call_tool(
                "list_messages", {"filters": {"chat_jid": "15550000003@s.whatsapp.net"}}
            )
            assert not recovered.isError and "synthetic-list-history" in json.dumps(recovered.model_dump())
            refreshed = await session.call_tool("sync_chat_lists", {})
            assert not refreshed.isError
            revoked = await session.call_tool("list_messages", {"filters": {"chat_jid": "15550000003@s.whatsapp.net"}})
            assert not revoked.isError and "synthetic-list-history" not in json.dumps(revoked.model_dump())
            unavailable = await session.call_tool(
                "send_message", {"recipient": "15550000001", "message": "must never send"}
            )
            assert unavailable.isError
    print("MCP contract: authenticated bridge, historical scope, read-only tools PASS")


asyncio.run(asyncio.wait_for(probe(), timeout=25))
