export type AccessProgramStatus = {
  requested?: string;
  applied?: string;
  confirmed: boolean;
  response_complete: boolean;
};
const programs = ["standard", "daybreak_blue", "daybreak_red"];

function parseObject(raw: string): Record<string, unknown> {
  const value: unknown = JSON.parse(raw.trim() || "{}");
  if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error("JSON 객체가 필요합니다");
  return value as Record<string, unknown>;
}

function accessPrograms(extra: Record<string, unknown>): Record<string, unknown> {
  if (!("access_programs" in extra)) return {};
  const value = extra.access_programs;
  if (!value || typeof value !== "object" || Array.isArray(value)) {
    throw new Error("access_programs는 JSON 객체여야 합니다");
  }
  return value as Record<string, unknown>;
}

export function daybreakValue(raw: string): string {
  try {
    const value = accessPrograms(parseObject(raw)).cyber;
    return typeof value === "string" && programs.includes(value) ? value : "";
  } catch {
    return "";
  }
}

export function withDaybreak(raw: string, value: string): string {
  if (value && !programs.includes(value)) throw new Error("지원하지 않는 Daybreak 등급입니다");
  const extra = parseObject(raw);
  const access = accessPrograms(extra);
  if (value) access.cyber = value;
  else delete access.cyber;
  if (Object.keys(access).length) extra.access_programs = access;
  else delete extra.access_programs;
  return JSON.stringify(extra);
}

export function extraBodyForFormat(format: string, raw: string): string {
  if (format !== "openai-responses" && format !== "codex-plan") return "{}";
  parseObject(raw);
  return raw.trim() || "{}";
}

export function daybreakTestMessage(status?: AccessProgramStatus): { text: string; warning: boolean } {
  const requested = status?.requested ? status.requested : "계정 기본값";
  if (!status?.response_complete || !status.applied || !programs.includes(status.applied)) {
    return {
      text: `Daybreak 적용 미확인 · 요청: ${requested} · 완료 응답의 적용 등급이 확인되지 않았습니다.`,
      warning: true,
    };
  }
  const details = `요청: ${requested} · 실제: ${status.applied}`;
  if (!status.confirmed || (status.requested && status.requested !== status.applied)) {
    return { text: `Daybreak 미적용 또는 요청 등급 불일치 · ${details}`, warning: true };
  }
  if (status.applied === "standard") return { text: `일반 접근 적용 확인 · ${details}`, warning: false };
  return {
    text: `Daybreak ${status.applied === "daybreak_blue" ? "Blue" : "Red"} 적용 확인 · ${details}`,
    warning: false,
  };
}
