import type { api as modelAPI } from "./api";

type RegistrationAPI = Pick<typeof modelAPI, "llmProfiles" | "saveLLMProfile" | "activateLLMProfile">;

// Account login never selects a runtime model. Registration is explicit and
// rereads profiles so a previously registered model keeps its own settings.
export async function registerPlanProfile(
  { model, models, activate = false }: { model: string; models: readonly string[]; activate?: boolean },
  api: RegistrationAPI,
) {
  if (!model || !models.includes(model)) throw new Error("계정 모델 목록에서 사용할 모델을 선택하세요");
  const find = async () =>
    (await api.llmProfiles()).find((profile) => profile.format === "codex-plan" && profile.model === model);
  let profile: { id: string } | undefined = await find();
  let created = false;
  if (!profile) {
    try {
      const { id } = await api.saveLLMProfile({
        name: `ChatGPT / Codex 플랜 · ${model}`,
        format: "codex-plan",
        model,
        streaming: true,
      });
      profile = { id: String(id) };
      created = true;
    } catch (error) {
      // Another tab can win the unique-name race. Never overwrite that row.
      profile = await find();
      if (!profile) throw error;
    }
  }
  const id = String(profile.id);
  if (activate) {
    const result = await api.activateLLMProfile(id);
    if (!result.ok || result.active_profile_reload === "failed" || result.active_profile_reload === "inactive") {
      throw new Error(
        "모델은 등록됐지만 실행 모델 적용에 실패했습니다. 모델 프로필에서 연결 테스트 후 다시 활성화하세요.",
      );
    }
  }
  return { id, created, activated: activate };
}
