"use client";

import { useState } from "react";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { api } from "@/lib/api";

export function useChatGPTPlan() {
  return useQuery({
    queryKey: ["chatgpt-plan-status"],
    queryFn: api.chatGPTPlanStatus,
    refetchInterval: (query) => (query.state.data?.in_progress ? 2000 : false),
    staleTime: 5000,
    retry: 1,
  });
}

export function ChatGPTPlanCard() {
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

  let connectionLabel = "Not connected";
  if (status.data?.connected) connectionLabel = `Connected${status.data.email ? `: ${status.data.email}` : ""}`;
  if (status.data?.in_progress) connectionLabel = "Waiting for approval in your browser...";
  if (status.isError) connectionLabel = "Could not read connection status.";
  if (status.isPending) connectionLabel = "Checking connection...";

  return (
    <Card className="gap-0 py-4">
      <CardContent className="grid gap-3 px-4">
        <div>
          <h2 className="font-medium">ChatGPT subscription</h2>
          <p className="text-muted-foreground text-sm">
            Connect an eligible ChatGPT account, then create a profile with the ChatGPT subscription (OAuth) format.
            This connection is shared by this ARTEX server. Only the ARTEX administrator can change it.
          </p>
        </div>
        <p className="text-sm" role="status">
          {connectionLabel}
        </p>
        {status.data?.error && <p className="text-destructive text-sm">{status.data.error}</p>}
        <div className="flex flex-wrap items-center gap-2">
          <Button onClick={signIn} disabled={busy || status.isPending || status.isError || status.data?.in_progress}>
            Continue with ChatGPT
          </Button>
          {status.data?.in_progress && (
            <Button variant="outline" onClick={() => stop(false)} disabled={busy}>
              Cancel sign-in
            </Button>
          )}
          {status.data?.in_progress && authorizationURL && (
            <a href={authorizationURL} target="_blank" rel="noopener noreferrer" className="text-sm underline">
              Open sign-in page
            </a>
          )}
          {status.data?.connected && (
            <Button variant="outline" onClick={() => stop(true)} disabled={busy}>
              Disconnect
            </Button>
          )}
          <a
            href="https://chatgpt.com/settings/usage"
            target="_blank"
            rel="noopener noreferrer"
            className="text-sm underline"
          >
            Manage ChatGPT usage
          </a>
          {status.isError && (
            <Button variant="outline" onClick={() => status.refetch()}>
              Retry
            </Button>
          )}
        </div>
        <p className="text-muted-foreground text-xs">
          Approval to use your ChatGPT plan is required. Available models and usage limits depend on your account.
          Tokens stay on the server; no API key is needed.
        </p>
      </CardContent>
    </Card>
  );
}
