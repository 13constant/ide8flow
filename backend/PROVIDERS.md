# Design providers

Choose a server default or connect a provider for one Studio session. Both use the existing generation endpoints for planning, page creation, multi-page flows, revisions and selection edits. The HTML editor needs a model with text output. Choose a vision-capable model for screenshot references.

| Provider ID | API | Alias |
| --- | --- | --- |
| `claude` | [Anthropic Messages](https://platform.claude.com/docs/en/api/messages/create) | `anthropic` |
| `openai` | [OpenAI Chat Completions](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create) | `chatgpt` |
| `deepseek` | [DeepSeek Chat Completions](https://api-docs.deepseek.com/) | |
| `qwen` | [Alibaba Cloud Model Studio](https://www.alibabacloud.com/help/en/model-studio/compatibility-of-openai-with-dashscope) | |
| `gemini` | [Google Gemini OpenAI compatibility](https://ai.google.dev/gemini-api/docs/openai) | |

The direct provider routes are backend-only. Studio's existing picker, web research and generated artwork use OpenRouter. Switching to a direct provider disables those OpenRouter generation features. Existing images remain embedded.

## Server default

Set `IDE8FLOW_AI_PROVIDER` to an ID above, `IDE8FLOW_AI_MODEL` to the provider's model ID and `IDE8FLOW_AI_KEY` to a provider API key in the server environment. Leave `IDE8FLOW_AI_URL` unset for a named provider. Restart the service. Any session using this default can incur charges. Existing custom Chat Completions deployments can keep using `IDE8FLOW_AI_URL` with no provider ID.

Qwen defaults to the international Singapore endpoint. For a workspace-specific endpoint set `IDE8FLOW_QWEN_WORKSPACE` to the workspace ID and `IDE8FLOW_QWEN_REGION` to the matching region, such as `ap-southeast-1` or `us-east-1`. These settings apply to server and session connections.

## Session API

Use the same session cookie created by `GET /api/workspace`. Send JSON with `Content-Type: application/json` for writes, including DELETE. Replace `{id}` with a direct provider ID. All URLs below are relative to the ide8flow origin.

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/ai/providers` | List providers and the active configuration. |
| POST | `/api/ai/{id}/models` | Send `{"key":"…"}` to list models without saving the key. |
| POST | `/api/ai/{id}/test` | Send a key and model to test a short text completion without saving. The test may incur charges and retry once on incomplete output. |
| PUT | `/api/ai/{id}` | Save and activate a key and model for the session. |
| GET | `/api/ai/{id}` | Read the model if this provider is active. |
| GET | `/api/ai/{id}/models` | List models with this provider's saved session key. |
| DELETE | `/api/ai/{id}` | Disconnect this session provider and return to the server default or local mode. |

For example, send the following request body to `PUT /api/ai/openai`, replacing both placeholders with your own values.

```json
{"key":"<OpenAI API key>","model":"<model ID>"}
```

The session holds one connection at a time, including OpenRouter. Saving another provider replaces the previous connection. Omit the key when changing models on the same provider. Send `{}` to its test route to check the saved connection. Keys are encrypted in session storage and never returned by the API. Preserve the existing `.openrouter.key` encryption sidecar with backups. Use HTTPS outside local development.

Catalogs show the first page returned by the provider and can include models that do not support the required chat or image input. A model ID can be supplied directly even when the catalog is unavailable.
