# ChatGPT subscription profiles

Open **System → LLM** (`/system/llm/`) as the `ARTEX` administrator.

1. Open **연결 인증** (Connection authentication), then **ChatGPT로 로그인** and approve plan usage in the browser. If the popup is blocked, use **로그인 페이지 열기**.
2. When the account shows **연결됨**, select a model from its catalog. Login connects the account; it does not create or activate a model profile.
3. Use **연결 테스트** to send a minimal request and inspect the actual reply. Saved models are tested with their stored settings and the server's OAuth grant.
4. Choose **모델 등록** to make it selectable in conversations, agents and tasks, or **등록 후 활성화** to also make it the active model. An existing OAuth profile is reused with its settings intact; **이 모델 활성화** activates that row without creating a duplicate.

API-key models are still created/edited under **Model profiles**. OAuth models remain editable there too. A failed reauthorization attempt is displayed separately from an existing saved account connection; model catalog or inference failures remain visible. A connected status is not a guarantee of available quota or model access.

An eligible ChatGPT account and permission to use its plan are required. Model availability and limits come from the selected account; no OpenAI API key is entered. The connection is shared by this ARTEX server, matching its existing global model-profile design. Only the built-in administrator can sign in, cancel sign-in, or disconnect it. Disconnect revokes the renewable session where possible and clears local tokens. If remote revocation cannot be confirmed, the UI directs the administrator to ChatGPT Settings. The issued account/client registration is retained for reauthorization; this version manages one server account.

The default Docker Compose deployment publishes `127.0.0.1:1459` for the loopback callback and sets `ARTEX_CHATGPT_CALLBACK_PORT=1459`. Use the browser on the same Windows/Linux/macOS machine running Docker. Native binaries choose an available loopback port unless that variable is set. For a remote deployment, arrange a loopback port forward to the callback listener before signing in; do not expose that port publicly.

The server stores its own grant in `keys/chatgpt-plan.json` inside the persistent keys volume, with atomic writes and owner-only file permissions. Preserve this private volume across updates. Tokens are never returned by the status/model/profile endpoints and must not be committed. ARTEX does not import Codex CLI credentials. Password changes, logout, or loss of the originating ARTEX session invalidate an unfinished sign-in callback.

Inference uses only `https://api.openai.com/v1/responses`, refreshes tokens before expiry, sends `store:false` and `stream:true`, namespaces ARTEX function tools, and requires `response.completed`. Synchronous helpers consume the stream internally. Unsupported preview request fields, including output caps and temperature, are omitted. Existing API-key profiles keep their original behavior.

Adapted from the OAuth implementation in `EunhoKim98/artex-cs`, revision `26a13266e2f2b1ebb1351e35703b40a32cebd61b`, for this repository's provider, authentication, and global-profile architecture. No source credentials or deployment configuration are imported. Both projects use AGPL-3.0.

The connection-authentication and explicit model-registration workflow was compared with [artex-cs](https://github.com/EunhoKim98/artex-cs/tree/d9162160c9e6a3f22e6fc585123367c91a80fdeb) on 2027-01-01. The connection-test path now binds the same server-owned grant as runtime inference; previously it returned `Continue with ChatGPT before using this profile` even after successful login. Regression coverage uses a local TLS endpoint and fixture tokens to check the official route, authenticated completion, forced streaming and rejection without a grant.

See the [2027-01-01 verification record](verification-2027-01-01-oauth.ko.md) for the live account connection, UI registration and activation results.

Daybreak is configured separately under **Model profiles → Edit → Advanced settings → Daybreak 접근 등급**. Both OAuth and Responses profiles persist `access_programs.cyber` for runtime requests and connection tests. OAuth accepts only this extra field and the official `standard`, `daybreak_blue`, `daybreak_red` values. Other Responses extras retain their existing behavior.

The test distinguishes a working connection from Daybreak access: `access_program.requested` records the selected tier, `applied` comes only from the final successful completed response, and `confirmed` requires matching tiers (or a confirmed provider default when no tier was selected). Missing response metadata remains unconfirmed. See [Daybreak setup and verification](daybreak.ko.md). Neither a selected value nor an `OK` reply grants or proves entitlement.

Protocol references: [registration and sign-in](https://developers.openai.com/siwc/token-sharing-open-source/sign-in), [models and inference](https://developers.openai.com/siwc/token-sharing-open-source/models-and-inference), [preview limitations](https://developers.openai.com/siwc/token-sharing-open-source/preview-limitations), and [accounts and sessions](https://developers.openai.com/siwc/token-sharing-open-source/profiles-and-sessions).
