"use client";

import { useState } from "react";

import { useQuery } from "@tanstack/react-query";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";
import { daybreakTestMessage } from "@/lib/daybreak";
import { registerPlanProfile } from "@/lib/plan-profile-registration";
import type { LLMProfile } from "@/lib/types";

export function PlanRegistration({
  connected,
  account,
  profiles,
  onRegistered,
}: {
  connected: boolean;
  account?: string;
  profiles: LLMProfile[];
  onRegistered: () => Promise<unknown>;
}) {
  const [model, setModel] = useState("");
  const [busy, setBusy] = useState(false);
  const [testResult, setTestResult] = useState<{ model: string; ok: boolean; warning?: boolean; text: string } | null>(
    null,
  );
  const catalog = useQuery({
    queryKey: ["chatgpt-plan-models", account],
    enabled: connected,
    queryFn: async () => {
      const result = await api.fetchLLMModels("codex-plan", "", "");
      if (!result.ok) throw new Error(result.error || "계정 모델 목록을 불러오지 못했습니다");
      return [...new Set(result.models ?? [])];
    },
    retry: false,
    refetchOnWindowFocus: false,
  });
  const models = connected && !catalog.isError ? (catalog.data ?? []) : [];
  const selected = models.includes(model) ? model : "";
  const registered = profiles.find((profile) => profile.format === "codex-plan" && profile.model === selected);
  const disabled = busy || !connected || catalog.isFetching || !selected;
  let activateLabel = registered ? "이 모델 활성화" : "등록 후 활성화";
  if (registered?.is_default) activateLabel = "현재 활성 모델";

  async function testConnection() {
    if (disabled) return;
    setBusy(true);
    setTestResult(null);
    try {
      const result = registered
        ? await api.testSavedLLMProfile(Number(registered.id))
        : await api.testLLM("codex-plan", selected, "", "");
      const access = daybreakTestMessage(result.access_program);
      setTestResult({
        model: selected,
        ok: result.ok,
        warning: access.warning,
        text: result.ok
          ? `연결 성공 · ${result.reply ?? "응답 확인됨"} (${result.latency_ms ?? 0} ms)\n${access.text}`
          : result.error || "연결 테스트에 실패했습니다",
      });
    } catch (error) {
      setTestResult({
        model: selected,
        ok: false,
        text: error instanceof Error ? error.message : "연결 테스트에 실패했습니다",
      });
    } finally {
      setBusy(false);
    }
  }

  async function register(activate: boolean) {
    if (disabled) return;
    setBusy(true);
    try {
      const result = await registerPlanProfile({ model: selected, models, activate }, api);
      await onRegistered();
      toast.success(result.activated ? "사용할 모델을 활성화했습니다" : "모델을 등록했습니다");
    } catch (error) {
      await onRegistered();
      toast.error(error instanceof Error ? error.message : "모델 등록에 실패했습니다");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="grid gap-3 border-t pt-4">
      <p className="text-muted-foreground text-sm">
        Daybreak 등급은 등록한 모델의 편집 → 고급 설정에서 선택합니다. 연결 테스트는 저장된 등급과 실제 적용 등급을
        비교합니다.
      </p>
      <div className="grid gap-2">
        <Label htmlFor="plan-model">사용할 ChatGPT / Codex 모델</Label>
        <select
          id="plan-model"
          value={selected}
          onChange={(event) => {
            setModel(event.target.value);
            setTestResult(null);
          }}
          disabled={!connected || busy || catalog.isFetching}
          className="h-10 w-full rounded-md border bg-background px-3 text-sm"
        >
          <option value="">{connected ? "계정 모델을 선택하세요" : "먼저 ChatGPT 계정을 연결하세요"}</option>
          {models.map((name) => (
            <option key={name} value={name}>
              {name}
              {profiles.some((profile) => profile.format === "codex-plan" && profile.model === name) ? " · 등록됨" : ""}
            </option>
          ))}
        </select>
      </div>
      {catalog.isFetching && (
        <p className="text-muted-foreground text-sm" role="status">
          계정 모델 목록을 불러오는 중…
        </p>
      )}
      {connected && catalog.isError && (
        <p className="text-destructive text-sm" role="alert">
          {catalog.error.message}
        </p>
      )}
      {connected && catalog.isSuccess && models.length === 0 && (
        <p className="text-muted-foreground text-sm">이 계정에서 사용할 수 있는 모델이 없습니다.</p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          variant="outline"
          disabled={!connected || busy || catalog.isFetching}
          onClick={() => void catalog.refetch()}
        >
          모델 목록 새로고침
        </Button>
        <Button variant="outline" disabled={disabled || !!registered} onClick={() => void register(false)}>
          {registered ? "이미 등록됨" : "모델 등록"}
        </Button>
        <Button variant="outline" disabled={disabled} onClick={() => void testConnection()}>
          연결 테스트
        </Button>
        <Button disabled={disabled || !!registered?.is_default} onClick={() => void register(true)}>
          {activateLabel}
        </Button>
      </div>
      {busy && (
        <p className="text-muted-foreground text-sm" role="status">
          요청을 처리하는 중…
        </p>
      )}
      {connected && testResult?.model === selected && (
        <p
          className={`whitespace-pre-line text-sm ${!testResult.ok || testResult.warning ? "text-destructive" : ""}`}
          role="status"
        >
          {testResult.text}
        </p>
      )}
    </div>
  );
}
