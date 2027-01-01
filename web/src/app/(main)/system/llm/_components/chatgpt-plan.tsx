"use client";

import { useState } from "react";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { api } from "@/lib/api";
import type { LLMProfile } from "@/lib/types";

import { PlanRegistration } from "./plan-registration";

export function useChatGPTPlan() {
  return useQuery({
    queryKey: ["chatgpt-plan-status"],
    queryFn: api.chatGPTPlanStatus,
    refetchInterval: (query) => (query.state.data?.in_progress ? 2000 : false),
    staleTime: 5000,
    retry: 1,
  });
}

export function ChatGPTPlanCard({
  profiles,
  onRegistered,
}: {
  profiles: LLMProfile[];
  onRegistered: () => Promise<unknown>;
}) {
  const status = useChatGPTPlan();
  const client = useQueryClient();
  const [busy, setBusy] = useState(false);
  const [authorizationURL, setAuthorizationURL] = useState("");
  const refresh = () => client.invalidateQueries({ queryKey: ["chatgpt-plan-status"] });

  async function signIn() {
    const popup = window.open("about:blank", "_blank");
    if (popup) popup.opener = null;
    setBusy(true);
    try {
      const result = await api.chatGPTPlanSignIn();
      const url = new URL(result.authorization_url);
      if (url.origin !== "https://auth.openai.com" || url.pathname !== "/api/accounts/authorize") {
        throw new Error("Unexpected ChatGPT authorization URL");
      }
      setAuthorizationURL(url.href);
      if (popup) popup.location.href = url.href;
      await refresh();
    } catch (error) {
      popup?.close();
      toast.error(error instanceof Error ? error.message : "Could not start ChatGPT sign-in");
    } finally {
      setBusy(false);
    }
  }

  async function stop(disconnect: boolean) {
    setBusy(true);
    try {
      if (disconnect) {
        const result = await api.chatGPTPlanDisconnect();
        if (!result.revocation_confirmed)
          toast.warning(
            "Disconnected locally. Remote revocation was not confirmed; disconnect ARTEX in ChatGPT Settings.",
          );
      } else await api.chatGPTPlanCancel();
      setAuthorizationURL("");
      await refresh();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Could not update ChatGPT connection");
    } finally {
      setBusy(false);
    }
  }

  let connectionLabel = "연결되지 않음";
  if (status.data?.connected) connectionLabel = `연결됨${status.data.email ? ` · ${status.data.email}` : ""}`;
  if (status.data?.in_progress) connectionLabel += " · 브라우저에서 로그인 승인 대기 중…";
  if (status.isError) connectionLabel = "연결 상태를 확인하지 못했습니다.";
  if (status.isPending) connectionLabel = "연결 상태 확인 중…";

  return (
    <Card className="gap-0 py-4" lang="ko">
      <CardContent className="grid gap-3 px-4">
        <div>
          <h2 className="font-medium">ChatGPT / Codex 플랜</h2>
          <p className="text-muted-foreground text-sm">
            ChatGPT 로그인은 계정 연결만 완료합니다. 아래에서 사용할 모델을 선택해 등록하면 대화·에이전트·Task의 모델
            목록에 표시됩니다. 로그인만으로 활성 모델은 바뀌지 않습니다.
          </p>
        </div>
        <p className="text-sm" role="status">
          {connectionLabel}
        </p>
        {status.data?.error && (
          <p className={status.data.connected ? "text-muted-foreground text-sm" : "text-destructive text-sm"}>
            {status.data.connected ? "이전 로그인 시도 오류 (저장된 계정 연결은 유지됨): " : ""}
            {status.data.error}
          </p>
        )}
        <div className="flex flex-wrap items-center gap-2">
          <Button onClick={signIn} disabled={busy || status.isPending || status.isError || status.data?.in_progress}>
            {status.data?.connected ? "ChatGPT 다시 연결" : "ChatGPT로 로그인"}
          </Button>
          {status.data?.in_progress && (
            <Button variant="outline" onClick={() => stop(false)} disabled={busy}>
              로그인 취소
            </Button>
          )}
          {status.data?.in_progress && authorizationURL && (
            <a href={authorizationURL} target="_blank" rel="noopener noreferrer" className="text-sm underline">
              로그인 페이지 열기
            </a>
          )}
          {status.data?.connected && (
            <Button variant="outline" onClick={() => stop(true)} disabled={busy}>
              연결 해제
            </Button>
          )}
          <a
            href="https://chatgpt.com/settings/usage"
            target="_blank"
            rel="noopener noreferrer"
            className="text-sm underline"
          >
            ChatGPT 사용량 관리
          </a>
          {status.isError && (
            <Button variant="outline" onClick={() => status.refetch()}>
              다시 확인
            </Button>
          )}
        </div>
        <p className="text-muted-foreground text-xs">
          사용할 수 있는 모델과 한도는 계정에 따라 다릅니다. 이 서버의 계정 연결은 공유되며 ARTEX 관리자만 변경할 수
          있습니다. 토큰은 서버에 보관되므로 API 키를 입력하지 않습니다.
        </p>
        <PlanRegistration
          connected={!!status.data?.connected && !status.isError && !status.data?.in_progress}
          account={status.data?.email}
          profiles={profiles}
          onRegistered={onRegistered}
        />
      </CardContent>
    </Card>
  );
}
