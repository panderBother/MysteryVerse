# Go AI Integration

`client/` is the minimal Go-to-Python transport for the internal Agent Runtime.

It propagates service identity, `request_id`, `trace_id` and
`Idempotency-Key`, supports context deadlines and bounded retry, performs strict
JSON decoding and validates the Agent response envelope.

It is not yet wired into AI DM, NPC or script-generation game flows. Game state
changes remain in Go domain/application code; an Agent response is only a
candidate or narrative output.

## Agent Run progress bridge

`progress/` wraps an `ai.Client`-compatible Runner and publishes viewer-directed
`ai_progress` lifecycle events through the existing Redis fanout boundary. The
calling application layer must supply the authorized viewer allowlist and a
valid AI job ULID. Publishing is best-effort and never changes the Agent Run
result. The bridge does not publish prompts, raw provider output, structured
output, secrets or token streams, and it is not yet wired to a business
endpoint.
