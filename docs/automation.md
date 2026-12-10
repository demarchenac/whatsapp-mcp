# Research automation

The companion `research-hub` inbox reads only its configured personal group,
deduplicates source URLs in a private SQLite ledger, and wakes T3 through a private
webhook when a research is pending. Research workers enqueue short summaries;
the inbox delivers them back to that same group. Its integration and operational
commands are included in the [research-hub companion](../integrations/research-hub/README.md)
and its [inbox guide](../integrations/research-hub/docs/whatsapp-inbox.md).

Automation explicitly opts into text sending: the bridge's `allowed_chats` contains
only the personal group and `enable_send` is true. The inbox refuses delivery if
the bridge policy contains another chat. This is separate from the default
read-only configuration, which remains unchanged for new installations.

`POST /api/send` accepts an optional uppercase alphanumeric `message_id` (10–64
characters), uses that identity for the WhatsApp send, and returns it as structured
data. The inbox records a pending summary before sending and excludes its body
and remote identity from link collection. Uncertain sends require reconciliation
against the local archive before another attempt; they are not blindly repeated.

Message text and image/video/document captions are archived for permitted chats.
Caption links can therefore enter the same deduplicated inbox as ordinary text.

To recover history that predates chat authorization, stop the running bridge and
use its administrator CLI with the same private `WHATSAPP_STORE_DIR`:

```sh
./bridge --backfill-chat ALLOWED_CHAT_JID --backfill-since 2026-12-09T00:00:00-05:00
```

This uses the existing linked session to request pages of 50 older messages from
the primary phone, starting from the oldest archived message. It exits when it
reaches the requested date or the phone provides no older history. Requests are
bounded by page count and timeout, respect the chat policy, and do not enable
ordinary message sending. Restart the normal bridge afterward. A history anchor
requires at least one archived message in that chat.

On-demand history is not guaranteed to contain every past message. A timed-out
request can be retried from the oldest stored anchor. Never expand the archive
policy simply to obtain group metadata or recover unrelated messages.
