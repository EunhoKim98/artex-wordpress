import assert from "node:assert/strict";
import test from "node:test";
import { registerPlanProfile } from "./plan-profile-registration.ts";

function fixture(initial = []) {
  const rows = [...initial];
  const calls = [];
  const api = {
    llmProfiles: async () => rows,
    saveLLMProfile: async (input) => {
      calls.push(["save", input]);
      const id = rows.length + 1;
      rows.push({ ...input, id: String(id) });
      return { id };
    },
    activateLLMProfile: async (id) => {
      calls.push(["activate", id]);
      return { ok: true, active_profile_reload: "applied" };
    },
  };
  return { api, rows, calls };
}
const selection = { model: "account-model", models: ["account-model"] };

test("registration creates an OAuth profile without changing the active model", async () => {
  const { api, rows, calls } = fixture();
  assert.deepEqual(await registerPlanProfile(selection, api), { id: "1", created: true, activated: false });
  assert.equal(rows[0].format, "codex-plan");
  assert.equal(rows[0].streaming, true);
  assert.equal(rows[0].api_key, undefined);
  assert.equal(calls.length, 1);
});

test("repeated registration reuses a matching plan profile and preserves its settings", async () => {
  const existing = { id: "9", format: "codex-plan", model: "account-model", name: "custom", proxy: "custom" };
  const { api, rows, calls } = fixture([existing]);
  assert.equal((await registerPlanProfile({ ...selection, activate: true }, api)).id, "9");
  assert.deepEqual(calls, [["activate", "9"]]);
  assert.deepEqual(rows, [existing]);
});

test("same model using an API key is a separate profile", async () => {
  const { api, rows } = fixture([{ id: "1", format: "openai", model: "account-model" }]);
  await registerPlanProfile(selection, api);
  assert.equal(rows.length, 2);
});

test("selection outside the account catalog cannot register or activate", async () => {
  const { api, calls } = fixture();
  await assert.rejects(registerPlanProfile({ model: "unknown", models: [], activate: true }, api));
  assert.deepEqual(calls, []);
});

test("a concurrent registration is reused after a name conflict", async () => {
  const { api, rows, calls } = fixture();
  api.saveLLMProfile = async () => {
    rows.push({ id: "8", format: "codex-plan", model: "account-model" });
    throw new Error("name conflict");
  };
  const result = await registerPlanProfile({ ...selection, activate: true }, api);
  assert.deepEqual(result, { id: "8", created: false, activated: true });
  assert.deepEqual(calls, [["activate", "8"]]);
});

test("save failure without a matching row remains a failure", async () => {
  const { api, calls } = fixture();
  api.saveLLMProfile = async () => { throw new Error("offline"); };
  await assert.rejects(registerPlanProfile({ ...selection, activate: true }, api), /offline/);
  assert.deepEqual(calls, []);
});

test("failed runtime reload must not report successful activation", async () => {
  const { api } = fixture();
  api.activateLLMProfile = async () => ({ ok: true, active_profile_reload: "failed" });
  await assert.rejects(registerPlanProfile({ ...selection, activate: true }, api), /적용/);
});
