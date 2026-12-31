import { ApiError, apiFetch, errorMessage } from "@/lib/api-fetch";

export type Declaration = "unknown" | "yes" | "no";
export type WordfenceDraft = {
  software_type: string;
  software_name: string;
  software_slug: string;
  version_operator: string;
  affected_versions: string;
  description: string;
  vulnerability_type: string;
  vulnerability_type_id: string;
  impact: string;
  cwe: string;
  authentication: string;
  code_references: string;
  references: string;
  researchers: string;
  poc_format: string;
  poc: string;
  environment: string;
  poc_tested: Declaration;
  ai_used: Declaration;
  cve_requested: Declaration;
  other_vendor_reported: Declaration;
  other_details: string;
  terms_agreed: boolean;
};
export type ReportAttachment = {
  id: string;
  name: string;
  media_type: string;
  size: number;
  sha256: string;
  created_at: string;
};
export type WordfenceReport = {
  schema: string;
  finding_id: number;
  draft: WordfenceDraft;
  revision: number;
  evidence_version: number;
  current_evidence_version: number;
  source: string;
  updated_at: string;
  stale: boolean;
  missing_fields: string[];
  markdown: string;
  attachments: ReportAttachment[];
};
export type WordfenceOptions = {
  vulnerability_types: { id: string; label: string; group: string }[];
  vulnerability_types_source: string;
  cwe: { id: string; name: string }[];
  cwe_source: { retrieved_at: string; source_url: string };
};

export function wordfencePath(id: string, resource = "wordfence-report", contextTask?: string, format?: string) {
  const query = new URLSearchParams();
  if (contextTask) query.set("context_task", contextTask);
  if (format) query.set("format", format);
  return `/exploration/findings/${encodeURIComponent(id)}/${resource}${query.size ? `?${query}` : ""}`;
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await apiFetch(path, init);
  if (!response.ok) throw new ApiError(await errorMessage(response, "보고서 요청 실패"), response.status);
  return response.json() as Promise<T>;
}

export const wordfenceReports = {
  get: (id: string, contextTask?: string) => request<WordfenceReport>(wordfencePath(id, undefined, contextTask)),
  options: (query: string) =>
    request<WordfenceOptions>(`/wordfence/report-options?cwe_query=${encodeURIComponent(query)}`),
  save: (id: string, draft: WordfenceDraft, revision: number, evidenceVersion: number, contextTask?: string) =>
    request<WordfenceReport>(wordfencePath(id, undefined, contextTask), {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ draft, revision, evidence_version: evidenceVersion }),
    }),
  upload: async (id: string, file: File, contextTask?: string) => {
    if (!file.size || file.size > 250 * 1024 * 1024)
      throw new Error("파일은 0바이트보다 크고 250 MiB 이하여야 합니다.");
    const body = new FormData();
    body.append("file", file);
    return request<ReportAttachment>(wordfencePath(id, "report-attachments", contextTask), { method: "POST", body });
  },
  remove: (id: string, attachment: ReportAttachment, contextTask?: string) =>
    request(wordfencePath(id, `report-attachments/${encodeURIComponent(attachment.id)}`, contextTask), {
      method: "DELETE",
    }),
  download: async (id: string, format: "markdown" | "json" | "zip" | ReportAttachment, contextTask?: string) => {
    const attachment = typeof format === "object" ? format : null;
    const path = attachment
      ? wordfencePath(id, `report-attachments/${encodeURIComponent(attachment.id)}`, contextTask)
      : wordfencePath(id, undefined, contextTask, format as string);
    const response = await apiFetch(path);
    if (!response.ok) throw new ApiError(await errorMessage(response, "다운로드 실패"), response.status);
    const url = URL.createObjectURL(await response.blob());
    const link = document.createElement("a");
    link.href = url;
    link.download =
      typeof format === "object" ? format.name : `finding-${id}-wordfence.${format === "markdown" ? "md" : format}`;
    document.body.appendChild(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  },
};

export function wordfenceDraftMarkdown(draft: WordfenceDraft): string {
  const fields: [string, string][] = [
    ["Type of Software", draft.software_type],
    ["Software Name", draft.software_name],
    ["Software Slug", draft.software_slug],
    ["Affected Version(s)", `${draft.version_operator} ${draft.affected_versions}`.trim()],
    ["Description of Vulnerability", draft.description],
    ["Vulnerability Type", draft.vulnerability_type],
    ["Impact Statement", draft.impact],
    ["Common Weakness (CWE) Type", draft.cwe],
    ["Authentication Level Required", draft.authentication],
    ["References to Affected Code", draft.code_references],
    ["References", draft.references],
    ["Contributing Researchers", draft.researchers],
    ["Proof of Concept Format", draft.poc_format],
    ["Proof of Concept", draft.poc],
    ["Environment, Settings and Configuration", draft.environment],
    ["PoC Tested Step-by-Step", draft.poc_tested],
    ["AI Used", draft.ai_used],
    ["CVE Requested from Another CNA", draft.cve_requested],
    ["Reported to Another Vendor", draft.other_vendor_reported],
    ["Other Details", draft.other_details],
    ["Submission Terms Acknowledged", String(draft.terms_agreed)],
  ];
  const id = draft.vulnerability_type_id ? `Vulnerability Type dropdown ID: ${draft.vulnerability_type_id}\n\n` : "";
  return `# Wordfence submission draft\n\nLocal draft only. Review against the current submission form before submitting.\n\n${id}${fields.map(([label, value]) => `## ${label}\n\n${value}\n\n`).join("")}`;
}
