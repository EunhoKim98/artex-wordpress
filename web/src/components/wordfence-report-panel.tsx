"use client";

import * as React from "react";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { DownloadIcon, FileVideoIcon, PaperclipIcon, SaveIcon, Trash2Icon } from "lucide-react";
import { toast } from "sonner";

import { Markdown } from "@/components/markdown";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { formatBytes } from "@/lib/format";
import { OPENED_RECORD } from "@/lib/query/client";
import {
  type ReportAttachment,
  type WordfenceDraft,
  wordfenceDraftMarkdown,
  wordfenceReports,
} from "@/lib/wordfence-report";

const selectClass = "h-9 w-full min-w-0 rounded-md border bg-background px-3 text-sm";
const longFields = [
  ["description", "Description of Vulnerability *", "관측한 원인·진입점·영향을 간결하게 설명하세요."],
  ["code_references", "References to Affected Code", "공개 저장소의 실제 코드 URL과 줄 번호"],
  ["references", "References", "관련 문서·근거 URL"],
  ["researchers", "Contributing Researchers", "본인 외 기여 연구자. 없으면 비워두세요."],
  [
    "poc",
    "What is your Proof of Concept? *",
    "실제로 검증한 단계 또는 실행 가능한 PoC. 관측한 결과와 예상 결과를 구분하세요.",
  ],
  [
    "environment",
    "Environment, settings and configuration *",
    "PHP·WordPress·MySQL 버전, 플러그인 버전, 최소 역할, 설치·설정과 재현 전제 조건",
  ],
  ["other_details", "Other Details", "다른 CNA에 요청한 CVE나 다른 업체에 보고한 사실 등"],
] as const;

function Field({ label, children, hint }: { label: string; children: React.ReactNode; hint?: string }) {
  const controls = React.Children.map(children, (child) => {
    if (React.isValidElement(child) && (child.type === Input || child.type === Textarea || child.type === "select")) {
      return React.cloneElement(child as React.ReactElement<React.HTMLAttributes<HTMLElement>>, {
        "aria-label": label,
      });
    }
    return child;
  });
  return (
    <fieldset className="grid min-w-0 gap-1.5 text-sm">
      <legend className="mb-1.5 font-medium">{label}</legend>
      {controls}
      {hint && <span className="text-muted-foreground text-xs">{hint}</span>}
    </fieldset>
  );
}

export function WordfenceReportPanel({
  findingId,
  contextTask,
  readOnly,
}: {
  findingId: string;
  contextTask?: string;
  readOnly?: boolean;
}) {
  const client = useQueryClient();
  const key = React.useMemo(() => ["wordfenceReport", findingId, contextTask], [findingId, contextTask]);
  const query = useQuery({
    queryKey: key,
    queryFn: () => wordfenceReports.get(findingId, contextTask),
    ...OPENED_RECORD,
  });
  const [draft, setDraft] = React.useState<WordfenceDraft | null>(null);
  const [revision, setRevision] = React.useState(0);
  const [evidenceVersion, setEvidenceVersion] = React.useState(0);
  const [dirty, setDirty] = React.useState(false);
  const [busy, setBusy] = React.useState(false);
  const [preview, setPreview] = React.useState(false);
  const [cweQuery, setCweQuery] = React.useState("");
  const [search, setSearch] = React.useState("");
  const uploadRef = React.useRef<HTMLInputElement>(null);
  const cweList = React.useId();
  const authList = React.useId();
  React.useEffect(() => {
    const timer = setTimeout(() => setSearch(cweQuery), 200);
    return () => clearTimeout(timer);
  }, [cweQuery]);
  const options = useQuery({
    queryKey: ["wordfenceReportOptions", search],
    queryFn: () => wordfenceReports.options(search),
    staleTime: 60_000,
    placeholderData: (previous) => previous,
  });
  React.useEffect(() => {
    if (query.data && !dirty) {
      setDraft(query.data.draft);
      setRevision(query.data.revision);
      setEvidenceVersion(query.data.current_evidence_version);
    }
  }, [query.data, dirty]);
  const locked = !!readOnly || busy;

  function patch<K extends keyof WordfenceDraft>(field: K, value: WordfenceDraft[K]) {
    const declaration = [
      "poc_tested",
      "ai_used",
      "cve_requested",
      "other_vendor_reported",
      "terms_agreed",
      "other_details",
    ].includes(field);
    setDraft(
      (current) =>
        current && {
          ...current,
          ...(!declaration ? { poc_tested: "unknown" as const, terms_agreed: false } : {}),
          [field]: value,
        },
    );
    setDirty(true);
  }
  async function save() {
    if (!draft || locked) return;
    setBusy(true);
    try {
      const saved = await wordfenceReports.save(findingId, draft, revision, evidenceVersion, contextTask);
      client.setQueryData(key, saved);
      setDraft(saved.draft);
      setRevision(saved.revision);
      setDirty(false);
      toast.success("Wordfence 제출 초안을 저장했습니다.");
    } catch (error) {
      toast.error((error as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function download(format: "markdown" | "json" | "zip" | ReportAttachment) {
    setBusy(true);
    try {
      await wordfenceReports.download(findingId, format, contextTask);
    } catch (error) {
      toast.error((error as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function upload(files: File[]) {
    if (locked) return;
    setBusy(true);
    try {
      for (const file of files) await wordfenceReports.upload(findingId, file, contextTask);
      toast.success("첨부파일을 저장했습니다.");
    } catch (error) {
      toast.error((error as Error).message);
    } finally {
      await query.refetch();
      setBusy(false);
    }
  }
  async function remove(attachment: ReportAttachment) {
    if (locked || !window.confirm(`첨부파일 '${attachment.name}'을 삭제할까요?`)) return;
    setBusy(true);
    try {
      await wordfenceReports.remove(findingId, attachment, contextTask);
      await query.refetch();
    } catch (error) {
      toast.error((error as Error).message);
    } finally {
      setBusy(false);
    }
  }

  if (query.error)
    return (
      <Card lang="ko">
        <CardContent className="space-y-2 pt-4">
          <p role="alert">보고서를 불러오지 못했습니다: {query.error.message}</p>
          <Button onClick={() => void query.refetch()}>다시 시도</Button>
        </CardContent>
      </Card>
    );
  if (!draft || !query.data)
    return (
      <p lang="ko" className="p-4 text-sm">
        Wordfence 보고서를 불러오는 중…
      </p>
    );
  const doc = query.data;
  const groups = [...new Set(options.data?.vulnerability_types.map((type) => type.group) ?? [])];
  const renderLongField = ([field, label, hint]: (typeof longFields)[number]) => (
    <Field key={field} label={label} hint={hint}>
      <Textarea
        rows={field === "poc" ? 12 : 4}
        className={field === "poc" ? "font-mono text-xs" : ""}
        value={draft[field]}
        onChange={(e) => patch(field, e.target.value)}
      />
    </Field>
  );

  return (
    <Card lang="ko" className="mx-auto max-w-5xl">
      <CardHeader className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="font-semibold text-base">Wordfence 제출 보고서</h2>
          <div className="flex flex-wrap gap-2">
            <Button variant="outline" size="sm" onClick={() => setPreview(!preview)}>
              {preview ? "항목 편집" : "미리보기"}
            </Button>
            <Button size="sm" onClick={() => void save()} disabled={locked || !dirty}>
              <SaveIcon />
              {busy ? "처리 중…" : "초안 저장"}
            </Button>
          </div>
        </div>
        <p className="text-muted-foreground text-xs">
          Wordfence 제출 양식 순서의 로컬 초안입니다. 모르는 값은 비워두고 확인 후 채우세요. 이 화면에서는 외부 제출을
          하지 않습니다.
        </p>
        {readOnly && <p className="text-sm">상속된 취약점은 읽기 전용입니다. 원본 태스크에서 편집하세요.</p>}
        {dirty && (
          <p role="status" className="text-amber-700 text-xs dark:text-amber-400">
            저장하지 않은 수정 내용이 있습니다. 다운로드는 마지막 저장본을 사용합니다.
          </p>
        )}
        {doc.stale && (
          <p role="alert" className="text-amber-700 text-sm dark:text-amber-400">
            연결된 HTTP 증적이 변경됐습니다. 내용을 다시 검토하고 저장하세요.
          </p>
        )}
        {doc.missing_fields.length > 0 && (
          <details className="text-xs">
            <summary className="cursor-pointer">저장본의 미완성·미확인 항목 {doc.missing_fields.length}개</summary>
            <ul className="mt-2 list-inside list-disc">
              {doc.missing_fields.map((field) => (
                <li key={field}>{field}</li>
              ))}
            </ul>
          </details>
        )}
        <div className="flex flex-wrap gap-2">
          <Button size="sm" variant="outline" disabled={busy || dirty} onClick={() => void download("markdown")}>
            <DownloadIcon />
            Markdown
          </Button>
          <Button size="sm" variant="outline" disabled={busy || dirty} onClick={() => void download("json")}>
            <DownloadIcon />
            JSON
          </Button>
          <Button size="sm" variant="outline" disabled={busy || dirty} onClick={() => void download("zip")}>
            <DownloadIcon />
            보고서·증적·첨부 ZIP
          </Button>
          <Button
            size="sm"
            variant="ghost"
            disabled={busy}
            onClick={() => {
              if (dirty && !window.confirm("저장하지 않은 수정을 버리고 서버 초안을 다시 불러올까요?")) return;
              setDirty(false);
              void query.refetch();
            }}
          >
            저장본 다시 불러오기
          </Button>
        </div>
      </CardHeader>
      <CardContent className="space-y-6">
        {preview ? (
          <div className="min-w-0 overflow-x-auto">
            <Markdown text={wordfenceDraftMarkdown(draft)} semanticHeadings />
          </div>
        ) : (
          <fieldset disabled={locked} className="min-w-0 space-y-5 disabled:opacity-75">
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label="Type of Software *">
                <select
                  className={selectClass}
                  value={draft.software_type}
                  onChange={(e) => patch("software_type", e.target.value)}
                >
                  <option value="">Select software type...</option>
                  {["WordPress Plugin", "WordPress Theme", "WordPress Core"].map((value) => (
                    <option key={value}>{value}</option>
                  ))}
                </select>
              </Field>
              <Field label="Software Name *">
                <Input value={draft.software_name} onChange={(e) => patch("software_name", e.target.value)} />
              </Field>
              <Field label="Software Slug *">
                <Input
                  placeholder="plugin-slug"
                  value={draft.software_slug}
                  onChange={(e) => patch("software_slug", e.target.value)}
                />
              </Field>
              <Field label="Affected Version(s) *" hint="실제로 취약점이 확인된 버전을 입력하세요.">
                <div className="flex gap-2">
                  <Input
                    className="w-20"
                    aria-label="Affected version operator"
                    value={draft.version_operator}
                    onChange={(e) => patch("version_operator", e.target.value)}
                  />
                  <Input
                    aria-label="Confirmed affected version"
                    value={draft.affected_versions}
                    onChange={(e) => patch("affected_versions", e.target.value)}
                  />
                </div>
              </Field>
            </div>
            {longFields.filter(([field]) => field === "description").map(renderLongField)}
            <Field
              label="Vulnerability Type *"
              hint="제출 폼 목록과 연구 허용 범위는 별개입니다. 현재 허용된 영향인지 다시 확인하세요."
            >
              <select
                className={selectClass}
                disabled={!options.data}
                value={draft.vulnerability_type_id}
                onChange={(e) => {
                  const selected = options.data?.vulnerability_types.find((type) => type.id === e.target.value);
                  setDraft({
                    ...draft,
                    vulnerability_type_id: selected?.id ?? "",
                    vulnerability_type: selected?.label ?? "",
                    poc_tested: "unknown",
                    terms_agreed: false,
                  });
                  setDirty(true);
                }}
              >
                <option value="">Select a vulnerability type...</option>
                {groups.map((group) => (
                  <optgroup key={group} label={group}>
                    {options.data?.vulnerability_types
                      .filter((type) => type.group === group)
                      .map((type) => (
                        <option key={type.id} value={type.id}>
                          {type.label}
                        </option>
                      ))}
                  </optgroup>
                ))}
              </select>
            </Field>
            {options.error && (
              <p role="alert" className="text-sm">
                유형·CWE 목록을 불러오지 못했습니다.{" "}
                <button type="button" className="underline" onClick={() => void options.refetch()}>
                  다시 시도
                </button>
              </p>
            )}
            <Field
              label="Impact Statement *"
              hint={`${Array.from(draft.impact).length}/200자 · 한 문장으로 실제 영향을 설명하세요.`}
            >
              <Input maxLength={200} value={draft.impact} onChange={(e) => patch("impact", e.target.value)} />
            </Field>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field
                label="Common Weakness (CWE) Type *"
                hint="번호·이름 검색 후 CWE 번호를 선택하세요. 검색 자료는 내장 MITRE 목록이며 제출 시 공식 폼과 대조하세요."
              >
                <Input
                  list={cweList}
                  placeholder="CWE-78 또는 이름 검색"
                  value={draft.cwe}
                  onChange={(e) => {
                    patch("cwe", e.target.value);
                    setCweQuery(e.target.value);
                  }}
                />
                <datalist id={cweList}>
                  {options.data?.cwe.map((entry) => (
                    <option key={entry.id} value={entry.id}>
                      {entry.id}: {entry.name}
                    </option>
                  ))}
                </datalist>
              </Field>
              <Field
                label="Authentication Level Required *"
                hint="필요한 최소 역할을 적고 공식 폼의 선택값과 대조하세요."
              >
                <Input
                  list={authList}
                  value={draft.authentication}
                  onChange={(e) => patch("authentication", e.target.value)}
                />
                <datalist id={authList}>
                  {[
                    "Unauthenticated",
                    "Subscriber",
                    "Customer",
                    "Contributor",
                    "Author",
                    "Editor",
                    "Administrator",
                  ].map((role) => (
                    <option key={role}>{role}</option>
                  ))}
                </datalist>
              </Field>
            </div>
            {longFields
              .filter(([field]) => ["code_references", "references", "researchers"].includes(field))
              .map(renderLongField)}
            <Field label="Proof of Concept format">
              <Input
                value={draft.poc_format}
                placeholder="Markdown / Python / Bash"
                onChange={(e) => patch("poc_format", e.target.value)}
              />
            </Field>
            {longFields.filter(([field]) => field === "poc" || field === "environment").map(renderLongField)}
            <div className="grid gap-4 sm:grid-cols-2">
              {(
                [
                  ["poc_tested", "PoC를 명시된 환경에서 단계별로 직접 재현·확인했습니까? *"],
                  ["ai_used", "보고서 작성 또는 취약점 발견에 AI를 사용했습니까? *"],
                  ["cve_requested", "다른 CNA에 CVE를 요청했습니까? *"],
                  ["other_vendor_reported", "소프트웨어 공급자 외 다른 업체에 보고했습니까? *"],
                ] as const
              ).map(([field, label]) => (
                <Field key={field} label={label}>
                  <select
                    className={selectClass}
                    value={draft[field]}
                    onChange={(e) => patch(field, e.target.value as "unknown" | "yes" | "no")}
                  >
                    <option value="unknown">미확인 · 직접 확인 필요</option>
                    <option value="yes">Yes</option>
                    <option value="no">No</option>
                  </select>
                </Field>
              ))}
            </div>
            {longFields.filter(([field]) => field === "other_details").map(renderLongField)}
            <p className="text-muted-foreground text-xs">
              자동 작성 초안은 AI 사용을 Yes로 기록합니다. 재현 인증과 이전 보고 여부는 실제 사실을 확인한 사람이
              선택하세요. 저장해도 취약점 검증 상태나 제출 상태는 바뀌지 않습니다.
            </p>
            <label className="flex items-start gap-2 text-sm">
              <input
                type="checkbox"
                checked={draft.terms_agreed}
                onChange={(e) => patch("terms_agreed", e.target.checked)}
                className="mt-1"
              />
              <span>
                Wordfence의 제출 동의·이용약관·개인정보 고지를 읽고 동의함을 직접 확인했습니다. *{" "}
                <a
                  href="https://www.wordfence.com/threat-intel/vulnerabilities/submit"
                  target="_blank"
                  rel="noreferrer"
                  className="underline"
                >
                  공식 제출 폼에서 문서 확인
                </a>
              </span>
            </label>
          </fieldset>
        )}
        <section className="space-y-3 border-t pt-4" aria-label="Video Demonstration and evidence attachments">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="font-medium text-sm">Video Demonstration · 증적 첨부</h3>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={locked}
              onClick={() => uploadRef.current?.click()}
            >
              <PaperclipIcon />
              영상·증적 첨부
            </Button>
          </div>
          <input
            type="file"
            multiple
            ref={uploadRef}
            className="hidden"
            onChange={(e) => {
              const files = Array.from(e.target.files ?? []);
              e.target.value = "";
              if (files.length) void upload(files);
            }}
          />
          <p className="text-muted-foreground text-xs">
            파일별 최대 250 MiB. MP4·WebM 재현 영상, 스크린샷, 로그, PoC 등을 원본으로 보관합니다. ZIP에는 첨부와 연결된
            원문 HTTP 증적도 포함되므로 제출 전 민감정보를 검토하세요.
          </p>
          {!doc.attachments.some((attachment) => attachment.media_type.startsWith("video/")) && (
            <p className="text-muted-foreground text-xs">
              아직 재현 영상이 첨부되지 않았습니다. 실제 재현 녹화 후 첨부하세요.
            </p>
          )}
          {doc.attachments.map((attachment) => (
            <div
              key={attachment.id}
              className="flex min-w-0 flex-wrap items-center gap-2 rounded-md border p-3 text-xs"
            >
              {attachment.media_type.startsWith("video/") ? (
                <FileVideoIcon className="size-4" />
              ) : (
                <PaperclipIcon className="size-4" />
              )}
              <div className="min-w-0 flex-1">
                <p className="break-all font-medium">
                  {attachment.name} · {formatBytes(attachment.size)}
                </p>
                <p className="break-all text-muted-foreground">SHA-256: {attachment.sha256}</p>
              </div>
              <Button
                variant="ghost"
                size="sm"
                disabled={busy}
                onClick={() => void download(attachment)}
                aria-label={`${attachment.name} 다운로드`}
              >
                <DownloadIcon />
              </Button>
              {!readOnly && (
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={locked}
                  onClick={() => void remove(attachment)}
                  aria-label={`${attachment.name} 삭제`}
                >
                  <Trash2Icon />
                </Button>
              )}
            </div>
          ))}
        </section>
      </CardContent>
    </Card>
  );
}
