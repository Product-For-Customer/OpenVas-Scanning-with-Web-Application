# Agentic Tool Calling: Audit and Implementation Plan

Date: 2026-11-04  
Status: Implementation in progress. The current branch contains code for the listed phases; acceptance review and staging verification remain outstanding.

## Goal

Make ARGUS Copilot execute real operations through tool calls, report verified outcomes, enforce permissions, and track scans through completion. The model must not authorize sensitive actions on the user's behalf.

## Audit basis

- Tool registry/executor: `backend/controller/copilot/tools.go`
- LLM clients, fallback, system prompt: `backend/controller/copilot/client.go`
- Chat/SSE: `backend/controller/copilot/handler.go`, `types.go`
- UI/transport: `frontend/src/component/copilot/`, `frontend/src/services/copilot.ts`
- Existing workflows: `backend/controller/discovery/`, `webscan/`, `remediation/`, `report/`, `gmp/`
- Static review completed. `go test ./controller/copilot -count=1` and `npm run build` passed. No end-to-end GMP/ZAP tool execution was performed.

## Current inventory

The registry exposes 23 names, including four aliases (`create_target`, `update_target`, `delete_target`, `create_task`), representing 19 primary capabilities.

| Category | Tools | Current behavior |
| --- | --- | --- |
| OpenVAS reads | `list_scan_tasks`, `get_task_status`, `list_scan_targets` | Call GMP |
| OpenVAS writes | `create_scan_target`, `update_scan_target`, `delete_scan_target`, `create_scan_task`, `start_scan_task`, `stop_scan_task`, `delete_scan_task`, `create_and_start_scan` | Call GMP; validation, confirmation, and partial outcomes need work |
| Credentials | `request_credential_input` | Renders a card; UI submits secrets directly to the backend |
| Local reads | `list_discovered_hosts`, `get_vulnerabilities_summary`, `get_remediation_script` | Read DB or generate a script; permission and DB error handling need review |
| Stubs | `trigger_nmap_discovery`, `trigger_webscan`, `trigger_remediation_rescan`, `generate_and_send_report` | Report success without invoking the corresponding workflow |

## Blocking findings

1. **Critical — deletion confirmation:** The model can supply `confirmed: true`. The server does not verify user-bound approval. The confirmation card sends a chat message and displays success before the server confirms deletion.
2. **Critical — false success:** Four stub tools report success without doing the work. `create_scan_task` can create a task but fail to auto-start it without clearly reporting the start failure.
3. **High — read permissions:** Several read tools lack `permission.Has` checks, and every role receives the full tool registry. Enforce view/manage permissions in the executor and filter advertised tools by role.
4. **High — untrusted history:** The system prompt says all IDs in prior assistant messages are real. The client supplies chat history. Resolve and verify objects before each action.
5. **High — contract mismatch:** `trigger_webscan` advertises `passive/active`; the handler accepts `baseline/full` and requires server-side confirmation for full scans. The prompt mentions `list_targets`, which is not registered.
6. **Medium — error propagation:** The Gemini path does not include `ExecuteTool` errors in its function response. Some fallback paths emit misleading action events or success text.
7. **Medium — ambiguous inputs and partial writes:** Some tools accept empty values or match the first target by substring. The target → task → start sequence needs structured partial-failure reporting.

## Implementation plan

### Phase 1 — Contracts and safeguards

1. Define canonical tool names, JSON schemas, required fields, permission categories, side effects, and result shapes. Remove redundant aliases or test every alias.
2. Validate inputs server-side: nonempty values, ID/IP/CIDR/URL formats, enums, existing objects, and ambiguous names. Never silently choose the first substring match.
3. Add server-side pending actions for destructive operations. Bind action, object ID, payload, user ID, nonce, and expiry. Confirm through a dedicated endpoint. A model-supplied boolean is not approval.
4. Enforce view/manage RBAC in the executor, even when a tool is hidden from a role's advertised registry.
5. Distinguish `completed`, `accepted`, `confirmation_required`, `partial_failure`, and `failed`. Emit `action_done` only when the contracted action occurred. Return verifiable IDs.

### Phase 2 — Replace the four stubs

| Tool | Required behavior | Minimum result |
| --- | --- | --- |
| `trigger_nmap_discovery` | Invoke discovery; validate configured subnet; reject concurrent jobs | Accepted status, subnet, start time, or real error |
| `trigger_webscan` | Resolve/create target and invoke ZAP; use `baseline/full`; require server-side confirmation for full scans | Target ID, result ID, scan type, status, or real error |
| `trigger_remediation_rescan` | Verify remediation and linked task; start GMP task as `RescanRemediation` does; write note/audit | Remediation ID, task ID, report ID, or real error |
| `generate_and_send_report` | Generate through the existing report flow, validate task/report and recipient, then deliver | Report ID, channel, delivery status, or real error |

Extract shared business logic into services used by both HTTP handlers and tools. Do not call handlers through fabricated HTTP contexts.

### Phase 3 — Complete the agent workflow

First add `get_discovery_status`, `get_webscan_status`, `list_webscan_results`, and `get_webscan_findings`. Add `get_report_delivery_status` if delivery jobs are tracked. Return stable IDs and explicit status.

Then consider `update_scan_task`, `list_scan_configs`, `list_scanners`, `list_port_lists`, scan schedule CRUD, `search_vulnerabilities`, `get_remediation`, `add_remediation_note`, and `update_remediation_status`, reusing existing APIs and permissions.

Do not expose user/role administration, credential secrets, permanent deletion, or remote fix-script execution until each has a dedicated contract, permissions, and confirmation design.

### Phase 4 — Prompt, UI, and verification

- Update the system prompt to trust verified tool results rather than chat history. Never call an `accepted` job complete.
- Return tool errors to the model on every provider path, including Gemini, and show meaningful errors in the UI.
- Make confirmation cards reflect server state: pending, completed, or failed. Preserve the action ID.
- Test registry/executor consistency, validation, RBAC, approval bypass/replay/expiry, partial failure, SSE, and UI behavior. Mock GMP, ZAP, and notifications; automated tests must not scan real targets.
- Run tests/build, then verify the full workflow in staging. Running containers need rebuilt images before source changes take effect.

## Acceptance criteria

- Every registered tool has an executor and a test proving its read result or side effect.
- No tool emits `completed` or `action_done` when the operation did not start or failed.
- The model cannot approve deletion or a full active web scan by supplying a boolean.
- Unauthorized users cannot invoke a tool, including by sending its name and arguments directly.
- Every action returns an identifier and trackable status; audit entries describe what happened.
- Go tests and the frontend build pass. Staging verification covers GMP, discovery, ZAP, and report delivery before claiming production readiness.

## Work agent prompt

> You are the implementation agent for ARGUS Copilot. Read `AGENTIC_TOOL_CALLING_PLAN.md`, then inspect current source because the working tree already contains uncommitted changes. Preserve those changes. Implement Phase 1 first, followed by Phases 2–4.
>
> For each tool, define its JSON schema, permission, side effect, success/accepted/failure result, and a test proving real behavior. Replace model-supplied confirmation with a server-side pending action bound to the user and object. Connect the four stub tools to real workflows by sharing business logic with existing handlers. Preserve active-scan confirmation and secret handling. Add read/status tools needed to track jobs through completion. Align prompt and UI with verified status.
>
> Do not scan real targets in automated tests. Use GMP/ZAP/notification mocks or test doubles. Run Go tests and the frontend build. Report changed files, contract changes, test results, limitations, and unfinished items. Do not claim production readiness without end-to-end staging verification.

## Auditor checklist

- [ ] Registry, schemas, and executor agree.
- [ ] Server-side approval resists bypass, replay, expiry, and cross-user use.
- [ ] SSE, tool results, and model text do not claim false success.
- [ ] Errors and partial failures reach the model and UI.
- [ ] Read/write permissions prevent cross-role data exposure.
- [ ] Audit entries and IDs make actions traceable.
- [ ] Automated tests cover important failure paths.
- [ ] Staging verification covers real workflows before a readiness claim.
