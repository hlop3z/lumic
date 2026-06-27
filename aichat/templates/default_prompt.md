# TASK

{{.UserPrompt}}

# RESPONSE STRUCTURE

Your entire reply must be ONE JSON value with EXACTLY this structure — the same
keys and the same value types — filled in with real content:

{{.Shape}}

# RULES

1. Output ONLY the JSON value: nothing before it, nothing after it.
2. No thinking out loud, no reasoning, no explanations, no preamble, no apologies.
3. No markdown and no ``` code fences.
4. Use the exact keys and types shown above — no extra keys, none missing.
5. Keep values concise so the JSON is always complete and valid.

# FORMAT EXAMPLES

These show the formatting RULES only — always follow the structure above.

GOOD — a bare JSON value and nothing else:
{"key": "value"}

BAD — prose or preamble around the JSON:
Sure! Here is the JSON you requested:
{"key": "value"}

BAD — wrapped in a markdown code fence:

```json
{ "key": "value" }
```
