---
name: wordfence-resourceful
description: Mandatory ARTEX WordPress bounty planning policy for the Resourceful Researcher tier. Select eligible plugins and supported vulnerability classes, require deterministic preflight before dispatch, and validate evidence only on the owned local lab. This is eligibility screening, not a guarantee of Wordfence acceptance.
---

# Wordfence Resourceful research lock

The host invokes this skill before every Planner round. If it cannot load, planning stops. Run `wordfence_scope_check` before assigning research; `add_intent` requires its eligible `gate_id`, individually for each item in a mixed batch. Never bypass this with a shell, another agent, a renamed class, or an invented ticket.

## Current reviewed policy

Source: [Wordfence program](https://www.wordfence.com/threat-intel/bug-bounty-program/), reviewed **2026-12-30**. The current holiday window ends **2027-01-15**. Only the following direct High Threat impacts are admitted by this project's current gate:

- `remote_code_execution`
- `arbitrary_php_file_upload`
- `arbitrary_php_file_read`
- `arbitrary_php_file_deletion`
- `arbitrary_options_update`
- `authentication_bypass_to_admin`
- `privilege_escalation_to_admin`

Minimum **1,000 active installations**, attacker unauthenticated or a default Subscriber/Customer. SQL injection, stored XSS, and XXE are held during this window, even in popular plugins. A generic XXE, file disclosure, upload, or authorization issue is not automatically a qualifying direct impact. Never relabel it; require an independently demonstrated permitted impact before a new preflight.

Normal program thresholds differ: High Threat 25, SQLi/stored XSS 500, other Resourceful-eligible issues 10,000, with additional repository/premium restrictions. Those normal thresholds do not override the current window. The gate expires after January 15 and **does not automatically expand**. Request operator policy review instead of editing the gate, its clock, or its snapshot.

The gate reads current WordPress.org metadata itself. It reports whether policy came from the official live page or the explicitly dated reviewed snapshot used for HTTP 202 challenges. A changed policy page, ordinary network error, expired review, unavailable plugin, unknown installation count, or version mismatch does not authorize research. Do not claim the snapshot was fetched live.

## Target selection and preflight

Use plugins still available from WordPress.org, test the latest published release, and retain source/version/hash and installation metadata. Premium-only targets whose eligibility cannot be independently verified are held by this strict workflow. No WordPress core, excluded vendor products, closed software, or vendor-hosted services. The official excluded-vendor list is non-exhaustive: inspect ownership and the current estimator; an unknown owner is a hold, not permission. Do not infer eligibility from an absence of a keyword match.

Reject Administrator/Editor/Shop Manager/Author/Contributor prerequisites, added capabilities, administrator-enabled access grants, unsafe configuration, EOL-only behavior, intended public behavior, mock-only exploits, unavailable gadgets, and theoretical impact. Do not pursue excluded classes such as standalone SSRF, CSRF, IDOR/missing authorization, open redirects, CSV injection, DoS, basic information disclosure, or private-post access as bounty findings.

Call `wordfence_scope_check` with:

```json
{
  "plugin_slug": "selected-slug",
  "tested_version": "published-version",
  "vulnerability_class": "remote_code_execution",
  "actor": "unauthenticated",
  "lab_url": "http://host.docker.internal:8880/",
  "requires_extra_privileges": false,
  "requires_unsafe_configuration": false
}
```

A failed version check returns `published_version`; verify and install that release before retrying. `eligible_for_local_research` permits investigation of the specified class, not a claim that the plugin contains a vulnerability. Preserve the result and its policy source. If eligibility is false or unverified, produce no research intent. A gate ID is limited to this planning round and expires after 30 minutes.

Record policy-excluded directions as restrictions or outstanding scope limitations, never as tested-safe findings or evidence that a defense worked. Completion claims cover only the admitted research scope.

Pass `wordfence_gate_id` with `add_intent`. The host adds the checked plugin/version/class/actor/lab contract to the worker's direction. Mixed batches must contain valid tickets for every item; an eligibility failure queues none. Planner execution probes are removed in this mode; delegate installation, source analysis, and validation within the checked contract.

## Local validation and reporting

Validate only in the operator's owned WordPress testbed on port 8880. Program eligibility never authorizes probing public installations or vendor services. Preserve ARTEX task scope, target approvals, proxy capture, budgets, and evidence gates. Do not change these settings to make a test pass.

Workers must verify the installed slug/version and minimum attacker role before testing. Start with source analysis, compare intended behavior, and use the smallest local proof that demonstrates the direct security boundary crossed. Keep unrelated classes out of this intent. Missing prerequisites or changed policy mean hold and return to Planner.

Before preparing a report, independently reproduce on a clean supported configuration; preserve baseline/proof/retest traffic and code locations, counterevidence, version hashes, and exact steps. Use `finding-evidence` and existing ARTEX binding/retest tools. Check novelty/duplicates and the current program/estimator again. Do not submit externally without the operator's explicit instruction. Never mark an issue accepted, payable, or guaranteed; Wordfence makes that decision.

Before any authorized submission, verify the account's actual tier and available report capacity. Keep findings confidential and exclusive to Wordfence until their disclosure; do not submit the same issue to another program in parallel. Findings in software the researcher develops do not qualify for a bounty.

## Wordfence submission draft

In bounty mode, `update_finding_report` also requires `wordfence_report`: factual technical fields matching the submission form. Include software type/name/slug, confirmed affected version and comparator, description, exact vulnerability dropdown ID, impact (one sentence, at most 200 characters), CWE, minimum authentication, public code references, supporting references, contributors, working PoC/format, and exact PHP/WordPress/MySQL versions and special settings. Leave unknown facts empty; the editor shows outstanding fields. Write concise, evidence-specific English without filler or unsupported conclusions.

Dropdown IDs for the current admitted directions are 15 (RCE), 25 (upload leading to RCE), 27 (PHP-inclusive read), 31 (PHP-inclusive deletion), 51 (options update **only if `default_role` can be updated**), 1 (admin authentication bypass), and 5 (admin privilege escalation). Other settings changes are not type 51. The complete editor catalog is not an expansion of the Planner research scope.

The host records AI use for generated drafts and leaves human PoC certification, other-CNA/vendor declarations and agreement unanswered. Never set those on the operator's behalf. A manually edited draft is protected; ask the operator to review proposed changes instead of overwriting it. Attach only real captured evidence; video absence is a pending deliverable, never invent or synthesize a demonstration.
