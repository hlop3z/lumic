# Lumic

A small, **stateless** HTTP microservice whose one job is request/reply to AI
chats (Ollama, OpenAI, Gemini, Anthropic) — always returning **validated JSON**.
Pick the provider, model, and output shape per request; the service holds no
state, so it scales horizontally.

## Run

```sh
go run ./cmd/server        # serves :8080 using ./config.json (or $LUMIC_CONFIG)
```

Config lives in `config.json` (see `config/config.example.json`). API keys stay
in the environment, referenced by name (`api_key_env`); Ollama needs none.

## Endpoints

| Method & path        | Purpose                                             |
| -------------------- | --------------------------------------------------- |
| `POST /v1/ask`       | Prompt + JSON `shape`/`schema` → parsed JSON output |
| `POST /v1/chat`      | Raw completion from a full `messages` list          |
| `GET  /v1/models`    | List models (`?provider=` or all configured)        |
| `GET  /v1/providers` | Configured providers + default models               |
| `GET  /healthz`      | Liveness                                            |

Per request you may override `provider`, `model`, `base_url`, `api_key`,
`temperature`, `max_tokens`, and `extra`; anything omitted falls back to config.

## Example

```sh
curl -s localhost:9081/v1/ask -H 'content-type: application/json' -d '{
  "provider": "ollama",
  "user_prompt": "Three short tips for better sleep.",
  "format": {
    "shape": "[\"tip\", \"tip\", \"tip\"]",
    "schema": {"type": "array", "items": {"type": "string"}, "minItems": 3}
  }
}'
# -> {"data":["...","...","..."],"model":"qwen3:8b","usage":{...}}
```

A runnable Python client is in `test.py` (`uv run --with httpx tests/test.py`).

## Develop

```sh
go test ./...
```

## Build

```sh
./build.sh                 # build lumic:latest
./build.sh -t v1.2.3       # tag => lumic:v1.2.3
./build.sh --run           # build, then run on :8080
./build.sh --run -p 9090   # build, then run on host :9090
./build.sh --push -t reg.example.com/lumic:v1   # build + push
```
