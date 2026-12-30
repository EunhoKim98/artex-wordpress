# ChatGPT subscription profiles

Open **System → LLM** (`/system/llm/`) as the `ARTEX` administrator.

1. In **ChatGPT subscription**, select **Continue with ChatGPT** and approve plan usage in the browser. If the popup is blocked, use **Open sign-in page**.
2. Create a model profile and select **ChatGPT subscription (OAuth)** as its format.
3. Load the connected account's models, select a model, and test the connection.
4. Save the profile and select **Set as active**, or bind it to the intended agents/tasks.

An eligible ChatGPT account and permission to use its plan are required. Model availability and limits come from the selected account; no OpenAI API key is entered. The connection is shared by this ARTEX server, matching its existing global model-profile design. Only the built-in administrator can sign in, cancel sign-in, or disconnect it. Disconnect revokes the renewable session where possible and clears local tokens. If remote revocation cannot be confirmed, the UI directs the administrator to ChatGPT Settings. The issued account/client registration is retained for reauthorization; this version manages one server account.

The default Docker Compose deployment publishes `127.0.0.1:1459` for the loopback callback and sets `ARTEX_CHATGPT_CALLBACK_PORT=1459`. Use the browser on the same Windows/Linux/macOS machine running Docker. Native binaries choose an available loopback port unless that variable is set. For a remote deployment, arrange a loopback port forward to the callback listener before signing in; do not expose that port publicly.

The server stores its own grant in `keys/chatgpt-plan.json` inside the persistent keys volume, with atomic writes and owner-only file permissions. Preserve this private volume across updates. Tokens are never returned by the status/model/profile endpoints and must not be committed. ARTEX does not import Codex CLI credentials. Password changes, logout, or loss of the originating ARTEX session invalidate an unfinished sign-in callback.

Inference uses only `https://api.openai.com/v1/responses`, refreshes tokens before expiry, sends `store:false` and `stream:true`, namespaces ARTEX function tools, and requires `response.completed`. Synchronous helpers consume the stream internally. Unsupported preview request fields, including output caps and temperature, are omitted. Existing API-key profiles keep their original behavior.

Adapted from the OAuth implementation in `EunhoKim98/artex-cs`, revision `26a13266e2f2b1ebb1351e35703b40a32cebd61b`, for this repository's provider, authentication, and global-profile architecture. No source credentials or deployment configuration are imported. Both projects use AGPL-3.0.

Protocol references: [registration and sign-in](https://developers.openai.com/siwc/token-sharing-open-source/sign-in), [models and inference](https://developers.openai.com/siwc/token-sharing-open-source/models-and-inference), [preview limitations](https://developers.openai.com/siwc/token-sharing-open-source/preview-limitations), and [accounts and sessions](https://developers.openai.com/siwc/token-sharing-open-source/profiles-and-sessions).
