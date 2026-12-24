# dockercompose

Portable deployment of **lumic** that talks to an **independent, external vLLM**
service over its OpenAI-compatible API.

## Files

| File                 | Purpose                                                   |
| -------------------- | --------------------------------------------------------- |
| `docker-compose.yml` | Builds and runs lumic; mounts `config.json` into it.      |
| `config.json`        | Provider config — set the vLLM URL and model here.        |
| `.env.example`       | Copy to `.env` for the host port and optional API key.    |

## Use

```sh
cp .env.example .env          # then edit if needed
docker compose up -d --build
docker compose logs -f
```

lumic is then on `http://localhost:${LUMIC_PORT}` (default `8080`).

## Point it at your vLLM

Edit `config.json` → `providers.openai`:

- **`base_url`** — your vLLM URL **with `/v1`**. vLLM defaults to port `8000`.
  - vLLM on the same Docker host: `http://host.docker.internal:8000/v1`
  - vLLM elsewhere: `http://<host-or-ip>:8000/v1`
- **`default_model`** — exactly the string vLLM was launched with (`--model ...`).
- **`api_key_env`** — only if vLLM runs with `--api-key`; otherwise delete this
  line. When set, put the value in `.env` as `VLLM_API_KEY`.

> vLLM speaks the OpenAI protocol, so it must be configured under the **`openai`**
> provider key. lumic rejects unknown provider names, so a `"vllm"` key won't work.

## Smoke test

```sh
curl -s localhost:8080/v1/ask -H 'content-type: application/json' -d '{
  "user_prompt": "Three short tips for better sleep.",
  "format": {
    "shape": "[\"tip\", \"tip\", \"tip\"]",
    "schema": {"type": "array", "items": {"type": "string"}, "minItems": 3}
  }
}'
```
