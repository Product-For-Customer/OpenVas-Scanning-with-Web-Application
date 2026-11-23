import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useNavigate } from "react-router-dom";
import {
  FiCpu,
  FiPlus,
  FiRefreshCw,
  FiUpload,
  FiSearch,
  FiAlertTriangle,
  FiCheckCircle,
  FiClock,
  FiZap,
  FiEdit2,
  FiTrash2,
  FiChevronDown,
  FiChevronRight,
  FiX,
  FiShield,
  FiArrowRight,
} from "react-icons/fi";
import { message } from "antd";
import { CustomSelect } from "../../component/ui/CustomSelect";
import {
  ListInventoryDevices,
  GetProductCatalog,
  CreateInventoryDevice,
  UpdateInventoryDevice,
  DeleteInventoryDevice,
  BulkImportInventory,
  TriggerOpenVASInventorySync,
  TriggerInventoryEvaluate,
  type DeviceInventoryDTO,
  type DeviceInventoryInput,
  type InventorySummaryDTO,
  type ProductCatalogItemDTO,
  type PatchUrgencyTier,
} from "../../services/inventory";
import { useStateContext } from "../../contexts/ProviderContext";
import { useLanguage } from "../../contexts/LanguageContext";
import { useAuth } from "../../contexts/AuthContext";

// ── Styling helpers ──────────────────────────────────────────────────────────

const urgencyBadgeClass = (u: PatchUrgencyTier | string) => {
  switch (u) {
    case "immediate":
      return "border-rose-300 bg-rose-100 text-rose-800 dark:border-rose-500/40 dark:bg-rose-500/20 dark:text-rose-200";
    case "critical":
      return "border-red-200 bg-red-50 text-red-700 dark:border-red-500/30 dark:bg-red-500/15 dark:text-red-300";
    case "high":
      return "border-orange-200 bg-orange-50 text-orange-700 dark:border-orange-500/30 dark:bg-orange-500/15 dark:text-orange-300";
    case "normal":
      return "border-amber-200 bg-amber-50 text-amber-700 dark:border-amber-500/30 dark:bg-amber-500/15 dark:text-amber-300";
    default:
      return "border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-500/30 dark:bg-emerald-500/15 dark:text-emerald-300";
  }
};

const urgencyGuidance = (u: PatchUrgencyTier | string, dueDate: string | null) => {
  const dueStr = dueDate ? new Date(dueDate).toLocaleDateString("en-GB") : "";
  switch (u) {
    case "immediate":
      return dueStr ? `Patch Immediately (Due: ${dueStr})` : "Patch within 24–72h (KEV / Active Exploit)";
    case "critical":
      return dueStr ? `Critical 7-Day SLA (Due: ${dueStr})` : "Patch within 7 days";
    case "high":
      return dueStr ? `High 30-Day SLA (Due: ${dueStr})` : "Patch within 30 days";
    case "normal":
      return dueStr ? `Scheduled 90-Day SLA (Due: ${dueStr})` : "Patch in next maintenance window (90d)";
    default:
      return "Up-to-date & Compliant";
  }
};

const buildPreviewCPE = (compType: string, vendor: string, product: string, version: string) => {
  const part = compType === "application" ? "a" : compType === "hardware" ? "h" : "o";
  const v = (vendor || "*").trim().toLowerCase().replace(/[\s/]+/g, "_");
  const p = (product || "*").trim().toLowerCase().replace(/[\s/]+/g, "_");
  const ver = (version || "*").trim().toLowerCase();
  return `cpe:2.3:${part}:${v}:${p}:${ver}:*:*:*:*:*:*:*`;
};

// ── Strict Validation Helpers ──────────────────────────────────────────────

const IPV4_RE = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/;
const IPV6_RE = /^[0-9a-fA-F:]+$/;
const CPE_IDENTIFIER_RE = /^[a-z0-9][a-z0-9._-]{0,63}$/;
const VERSION_TOKEN_RE = /^[a-zA-Z0-9][a-zA-Z0-9._()+:-]{0,63}$/;
const CPE_ATTR_RE = /^(\*|-|[a-zA-Z0-9._+-]{1,64})$/;
const UNSAFE_TEXT_RE = /[<>]/;

const validateHostIP = (raw: string): string => {
  const ip = raw.trim();
  if (!ip) return ""; // empty = Global Watchlist
  const m = ip.match(IPV4_RE);
  if (m) {
    const octets = [Number(m[1]), Number(m[2]), Number(m[3]), Number(m[4])];
    if (octets.every((o) => o >= 0 && o <= 255)) return "";
    return "Each IPv4 octet must be between 0 and 255";
  }
  if (IPV6_RE.test(ip) && ip.includes(":") && ip.split(":").length <= 8) {
    return "";
  }
  return "Must be a valid IPv4 or IPv6 address (or leave empty for Global Watchlist)";
};

const validateVendorProduct = (label: string, raw: string): string => {
  const norm = raw.trim().toLowerCase().replace(/[\s/]+/g, "_");
  if (!norm) return `${label} is required`;
  if (norm === "*" || norm === "-") return `${label} cannot be a wildcard (* or -)`;
  if (!CPE_IDENTIFIER_RE.test(norm)) {
    return `Only letters, digits, underscores (_), hyphens (-), and dots (.) allowed`;
  }
  return "";
};

const validateVersionInput = (raw: string): string => {
  const v = raw.trim();
  if (!v) return "Version is required";
  if (!VERSION_TOKEN_RE.test(v)) {
    return "Must start with letter/number and contain only [a-zA-Z0-9._+-]";
  }
  return "";
};

const validateSafeText = (label: string, raw: string, maxLen: number): string => {
  const s = raw.trim();
  if (!s) return "";
  if (s.length > maxLen) return `${label} cannot exceed ${maxLen} characters`;
  if (UNSAFE_TEXT_RE.test(s)) return `${label} cannot contain '<' or '>' characters`;
  return "";
};

const validateCPE23Input = (raw: string): string => {
  const cpe = raw.trim().toLowerCase();
  if (!cpe) return "CPE 2.3 URI cannot be empty";
  if (/\s/.test(cpe)) return "Whitespace is not allowed in CPE 2.3 URI";
  if (!cpe.startsWith("cpe:2.3:")) return 'Must start with "cpe:2.3:"';
  const parts = cpe.split(":");
  if (parts.length < 6 || parts.length > 13) {
    return `Expected 13 colon-separated fields (cpe:2.3:o:vendor:product:version:...), got ${parts.length}`;
  }
  const part = parts[2];
  if (part !== "o" && part !== "a" && part !== "h") {
    return `Invalid CPE part "${part}" — must be "o" (OS/Firmware), "a" (App), or "h" (Hardware)`;
  }
  if (!CPE_IDENTIFIER_RE.test(parts[3])) {
    return `CPE vendor "${parts[3]}" must be a valid identifier (cannot be "*" or empty)`;
  }
  if (!CPE_IDENTIFIER_RE.test(parts[4])) {
    return `CPE product "${parts[4]}" must be a valid identifier (cannot be "*" or empty)`;
  }
  if (parts[5] !== "*" && parts[5] !== "-" && !VERSION_TOKEN_RE.test(parts[5])) {
    return `CPE version "${parts[5]}" contains invalid characters`;
  }
  for (let i = 6; i < parts.length; i++) {
    if (!CPE_ATTR_RE.test(parts[i])) {
      return `Invalid CPE attribute "${parts[i]}" at field #${i + 1}`;
    }
  }
  return "";
};

// ── Add / Edit Modal ─────────────────────────────────────────────────────────

export const InventoryFormModal: React.FC<{
  initial?: DeviceInventoryDTO | null;
  defaultHostIP?: string;
  catalog: ProductCatalogItemDTO[];
  currentColor: string;
  accentGrad: string;
  onClose: () => void;
  onSaved: (saved: DeviceInventoryDTO) => void;
}> = ({ initial, defaultHostIP, catalog, currentColor, accentGrad, onClose, onSaved }) => {
  const [saving, setSaving] = useState(false);
  const [selectedPreset, setSelectedPreset] = useState<string>("");
  const [form, setForm] = useState<DeviceInventoryInput>({
    host_ip: initial?.host_ip ?? defaultHostIP ?? "",
    hostname: initial?.hostname ?? "",
    device_name: initial?.device_name ?? "",
    hardware_model: initial?.hardware_model ?? "",
    serial_number: initial?.serial_number ?? "",
    component_type: initial?.component_type ?? "firmware",
    vendor: initial?.vendor ?? "",
    product: initial?.product ?? "",
    version: initial?.version ?? "",
    target_fix_version: initial?.target_fix_version ?? "",
    cpe23_uri: initial?.cpe23_uri ?? "",
    eol_slug: initial?.eol_slug ?? "",
    eol_date: initial?.eol_date ? initial.eol_date.slice(0, 10) : "",
    notes: initial?.notes ?? "",
  });

  const handlePresetChange = (presetId: string) => {
    setSelectedPreset(presetId);
    const found = catalog.find((c) => c.id === presetId);
    if (!found) return;
    setForm((prev) => ({
      ...prev,
      component_type: found.component_type,
      vendor: found.vendor,
      product: found.product,
      eol_slug: found.eol_slug,
      version: prev.version || found.sample_version,
      cpe23_uri: buildPreviewCPE(
        found.component_type,
        found.vendor,
        found.product,
        prev.version || found.sample_version
      ),
    }));
  };

  const cpePreview = useMemo(
    () =>
      form.cpe23_uri?.trim() ||
      buildPreviewCPE(form.component_type || "firmware", form.vendor, form.product, form.version),
    [form.cpe23_uri, form.component_type, form.vendor, form.product, form.version]
  );

  // Live per-field validation errors
  const hostIPError = useMemo(() => validateHostIP(form.host_ip ?? ""), [form.host_ip]);
  const deviceNameError = useMemo(() => validateSafeText("Device Name", form.device_name ?? "", 120), [form.device_name]);
  const hwModelError = useMemo(() => validateSafeText("Hardware Model", form.hardware_model ?? "", 120), [form.hardware_model]);
  const vendorError = useMemo(
    () => (form.vendor.trim() ? validateVendorProduct("Vendor", form.vendor) : ""),
    [form.vendor]
  );
  const productError = useMemo(
    () => (form.product.trim() ? validateVendorProduct("Product", form.product) : ""),
    [form.product]
  );
  const versionError = useMemo(
    () => (form.version.trim() ? validateVersionInput(form.version) : ""),
    [form.version]
  );
  const cpeError = useMemo(() => {
    if (!form.cpe23_uri?.trim() && (!form.vendor.trim() || !form.product.trim())) {
      return "";
    }
    return validateCPE23Input(cpePreview);
  }, [form.cpe23_uri, form.vendor, form.product, cpePreview]);
  const notesError = useMemo(() => validateSafeText("Notes", form.notes ?? "", 500), [form.notes]);

  const hasFormErrors = !!(
    hostIPError ||
    deviceNameError ||
    hwModelError ||
    vendorError ||
    productError ||
    versionError ||
    cpeError ||
    notesError ||
    !form.vendor.trim() ||
    !form.product.trim() ||
    !form.version.trim()
  );

  // When the user edits the CPE 2.3 string directly, sync valid part/vendor/product/version back up
  const handleCustomCPEChange = (raw: string) => {
    const cleaned = raw.replace(/\s+/g, "");
    const parts = cleaned.split(":");
    setForm((prev) => {
      const next = { ...prev, cpe23_uri: cleaned };
      if (cleaned.toLowerCase().startsWith("cpe:2.3:") && parts.length >= 6) {
        const part = parts[2]?.toLowerCase();
        if (part === "a") next.component_type = "application";
        else if (part === "h") next.component_type = "hardware";
        else if (part === "o" && prev.component_type !== "os") next.component_type = "firmware";

        if (parts[3] && parts[3] !== "*" && CPE_IDENTIFIER_RE.test(parts[3].toLowerCase())) {
          next.vendor = parts[3].toLowerCase();
        }
        if (parts[4] && parts[4] !== "*" && CPE_IDENTIFIER_RE.test(parts[4].toLowerCase())) {
          next.product = parts[4].toLowerCase();
        }
        if (parts[5] && parts[5] !== "*" && parts[5] !== "-" && VERSION_TOKEN_RE.test(parts[5])) {
          next.version = parts[5];
        }
      }
      return next;
    });
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const vErr = validateVendorProduct("Vendor", form.vendor);
    const pErr = validateVendorProduct("Product", form.product);
    const verErr = validateVersionInput(form.version);
    const cErr = validateCPE23Input(cpePreview);
    if (hostIPError || deviceNameError || hwModelError || vErr || pErr || verErr || cErr || notesError) {
      message.warning(hostIPError || deviceNameError || hwModelError || vErr || pErr || verErr || cErr || notesError);
      return;
    }
    setSaving(true);
    const payload: DeviceInventoryInput = {
      ...form,
      vendor: form.vendor.trim(),
      product: form.product.trim(),
      version: form.version.trim(),
      cpe23_uri: cpePreview,
      eol_date: form.eol_date ? form.eol_date : null,
    };

    try {
      const res = initial
        ? await UpdateInventoryDevice(initial.id, payload)
        : await CreateInventoryDevice(payload);
      setSaving(false);

      if (!res) {
        message.error("Failed to save inventory entry — please check your inputs");
        return;
      }
      if (initial && initial.version !== payload.version && res.patch_urgency === "compliant") {
        message.success(
          `Updated firmware to v${res.version} — device is now COMPLIANT and linked remediation tasks were verified closed!`
        );
      } else {
        message.success(initial ? "Firmware inventory updated & re-evaluated" : "Added to inventory & evaluated CVEs");
      }
      onSaved(res);
    } catch {
      setSaving(false);
      message.error("Failed to save inventory entry");
    }
  };

  const inputCls =
    "w-full rounded-lg border border-slate-200/80 bg-white px-3 py-2 text-[12.5px] text-slate-700 outline-none transition focus:border-blue-400 dark:border-white/10 dark:bg-white/5 dark:text-white/85";
  const labelCls =
    "mb-1 block text-[10.5px] font-bold uppercase tracking-wider text-slate-400 dark:text-white/40";

  return createPortal(
    <div className="fixed inset-0 z-9999 flex items-center justify-center p-4">
      <div className="absolute inset-0 bg-black/50 backdrop-blur-[2px]" onClick={saving ? undefined : onClose} />
      <div className="relative z-10 flex max-h-[92vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl bg-white shadow-2xl dark:bg-[#12101f]">
        <div className="flex items-center justify-between border-b border-slate-100 px-6 py-4 dark:border-white/8">
          <div className="flex items-center gap-3">
            <span
              className="flex h-9 w-9 items-center justify-center rounded-xl text-white shadow-sm"
              style={{ background: accentGrad }}
            >
              <FiCpu className="text-[16px]" />
            </span>
            <div>
              <p className="text-[10px] font-bold uppercase tracking-widest" style={{ color: currentColor }}>
                CPE 2.3 · FIRMWARE & PRODUCT INVENTORY
              </p>
              <h3 className="text-[15px] font-bold text-slate-800 dark:text-white/90">
                {initial ? `Update Firmware / Product (${initial.vendor} ${initial.product})` : "Register Device / Firmware Product"}
              </h3>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="flex h-8 w-8 items-center justify-center rounded-xl text-slate-400 hover:bg-slate-100 dark:hover:bg-white/8"
          >
            <FiX />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="flex-1 space-y-4 overflow-y-auto px-6 py-5">
          {/* 1. Catalog Preset Picker */}
          <div className="rounded-xl border border-blue-100 bg-blue-50/50 p-3.5 dark:border-blue-500/20 dark:bg-blue-500/8">
            <label className={labelCls}>Quick Select from Built-in Product Catalog (Auto-fills CPE 2.3)</label>
            <CustomSelect
              value={selectedPreset}
              onChange={(val) => handlePresetChange(val)}
              placeholder="— Select Firewall / Switch / Router / Server OS Preset —"
              searchPlaceholder="Search Fortinet, Dell OS10, Cisco, MikroTik, Ubuntu…"
              searchable={true}
              options={[
                { value: "", label: "— Custom Vendor / Product (Manual Input) —" },
                ...catalog.map((c) => ({
                  value: c.id,
                  label: `[${c.category.toUpperCase()}] ${c.label} (sample: v${c.sample_version})`,
                })),
              ]}
            />
          </div>

          {/* 2. Host & Hardware Identification (3 balanced columns) */}
          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
            <div>
              <label className={labelCls}>Host IP Address</label>
              <input
                type="text"
                placeholder="e.g. 192.168.1.1 (optional)"
                value={form.host_ip ?? ""}
                onChange={(e) => setForm((p) => ({ ...p, host_ip: e.target.value }))}
                aria-invalid={!!hostIPError}
                className={`${inputCls} font-mono ${hostIPError ? "border-red-400 focus:border-red-500 dark:border-red-500/60" : ""}`}
              />
              {hostIPError && (
                <p className="mt-1 flex items-center gap-1 text-[10.5px] text-red-500">
                  <FiAlertTriangle className="shrink-0 text-[10px]" /> {hostIPError}
                </p>
              )}
            </div>
            <div>
              <label className={labelCls}>Device / Asset Name</label>
              <input
                type="text"
                maxLength={120}
                placeholder="e.g. HQ-Core-FW01"
                value={form.device_name ?? ""}
                onChange={(e) => setForm((p) => ({ ...p, device_name: e.target.value }))}
                className={`${inputCls} ${deviceNameError ? "border-red-400 focus:border-red-500" : ""}`}
              />
              {deviceNameError && (
                <p className="mt-1 text-[10.5px] text-red-500">{deviceNameError}</p>
              )}
            </div>
            <div>
              <label className={labelCls}>Hardware Model</label>
              <input
                type="text"
                maxLength={120}
                placeholder="e.g. FortiGate-100F"
                value={form.hardware_model ?? ""}
                onChange={(e) => setForm((p) => ({ ...p, hardware_model: e.target.value }))}
                className={`${inputCls} ${hwModelError ? "border-red-400 focus:border-red-500" : ""}`}
              />
              {hwModelError && (
                <p className="mt-1 text-[10.5px] text-red-500">{hwModelError}</p>
              )}
            </div>
          </div>

          {/* 3. Component Type & Version + Vendor & Product (2x2 clean grid) */}
          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
            <div>
              <label className={labelCls}>Component Type *</label>
              <CustomSelect
                value={form.component_type ?? "firmware"}
                onChange={(val) => setForm((p) => ({ ...p, component_type: val, cpe23_uri: "" }))}
                searchable={false}
                options={[
                  { value: "firmware", label: "Firmware / Network OS" },
                  { value: "os", label: "Operating System (OS)" },
                  { value: "application", label: "Application / Service" },
                  { value: "hardware", label: "Hardware Appliance" },
                ]}
              />
            </div>
            <div>
              <label className={labelCls}>Installed Firmware / Version *</label>
              <input
                type="text"
                required
                maxLength={64}
                placeholder="e.g. 7.2.4 or 10.5.5.5"
                value={form.version}
                onChange={(e) => setForm((p) => ({ ...p, version: e.target.value, cpe23_uri: "" }))}
                className={`${inputCls} font-mono font-bold ${versionError ? "border-red-400 focus:border-red-500" : ""}`}
              />
              {versionError && (
                <p className="mt-1 flex items-center gap-1 text-[10.5px] text-red-500">
                  <FiAlertTriangle className="shrink-0 text-[10px]" /> {versionError}
                </p>
              )}
            </div>
            <div>
              <label className={labelCls}>Vendor (CPE Identifier) *</label>
              <input
                type="text"
                required
                maxLength={64}
                placeholder="e.g. fortinet, dell, cisco, mikrotik"
                value={form.vendor}
                onChange={(e) => setForm((p) => ({ ...p, vendor: e.target.value, cpe23_uri: "" }))}
                className={`${inputCls} ${vendorError ? "border-red-400 focus:border-red-500" : ""}`}
              />
              {vendorError && (
                <p className="mt-1 flex items-center gap-1 text-[10.5px] text-red-500">
                  <FiAlertTriangle className="shrink-0 text-[10px]" /> {vendorError}
                </p>
              )}
            </div>
            <div>
              <label className={labelCls}>Product (CPE Identifier) *</label>
              <input
                type="text"
                required
                maxLength={64}
                placeholder="e.g. fortios, smartfabric_os10, ios_xe"
                value={form.product}
                onChange={(e) => setForm((p) => ({ ...p, product: e.target.value, cpe23_uri: "" }))}
                className={`${inputCls} ${productError ? "border-red-400 focus:border-red-500" : ""}`}
              />
              {productError && (
                <p className="mt-1 flex items-center gap-1 text-[10.5px] text-red-500">
                  <FiAlertTriangle className="shrink-0 text-[10px]" /> {productError}
                </p>
              )}
            </div>
          </div>

          {/* 4. CPE URI (2/3 width) & EOL Date (1/3 width) */}
          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-12">
            <div className="sm:col-span-8">
              <div className="mb-1 flex items-center justify-between">
                <label className="block text-[10.5px] font-bold uppercase tracking-wider text-slate-400 dark:text-white/40">
                  Generated / Custom CPE 2.3 URI *
                </label>
                {form.cpe23_uri && (
                  <button
                    type="button"
                    onClick={() => setForm((p) => ({ ...p, cpe23_uri: "" }))}
                    className="text-[10px] font-semibold text-blue-500 hover:underline"
                  >
                    Reset to Auto-Generated
                  </button>
                )}
              </div>
              <input
                type="text"
                value={cpePreview}
                onChange={(e) => handleCustomCPEChange(e.target.value)}
                aria-invalid={!!cpeError}
                className={`${inputCls} font-mono text-[11.5px] ${
                  cpeError
                    ? "border-red-400 focus:border-red-500 dark:border-red-500/60"
                    : "border-emerald-200/80 dark:border-emerald-500/20"
                }`}
              />
              {cpeError ? (
                <p className="mt-1 flex items-center gap-1 text-[10.5px] text-red-500">
                  <FiAlertTriangle className="shrink-0 text-[10px]" /> {cpeError}
                </p>
              ) : (
                <p className="mt-1 text-[10px] text-slate-400 dark:text-white/35">
                  Format: <code className="font-mono">cpe:2.3:[o|a|h]:vendor:product:version:*:*:*:*:*:*:*</code> (only lowercase a-z, 0-9, . _ -)
                </p>
              )}
            </div>
            <div className="sm:col-span-4">
              <label className={labelCls}>Warranty / EOL Date</label>
              <input
                type="date"
                value={form.eol_date ?? ""}
                onChange={(e) => setForm((p) => ({ ...p, eol_date: e.target.value }))}
                className={inputCls}
              />
            </div>
          </div>

          {/* 5. Notes */}
          <div>
            <label className={labelCls}>Notes / Location / Serial Number</label>
            <input
              type="text"
              maxLength={500}
              placeholder="Optional maintenance notes, rack location, or serial number"
              value={form.notes ?? ""}
              onChange={(e) => setForm((p) => ({ ...p, notes: e.target.value }))}
              className={`${inputCls} ${notesError ? "border-red-400 focus:border-red-500" : ""}`}
            />
            {notesError && (
              <p className="mt-1 text-[10.5px] text-red-500">{notesError}</p>
            )}
          </div>

          <div className="flex items-center justify-end gap-2.5 border-t border-slate-100 pt-4 dark:border-white/8">
            <button
              type="button"
              onClick={onClose}
              disabled={saving}
              className="rounded-xl border border-slate-200 px-4 py-2 text-[12.5px] font-semibold text-slate-600 hover:bg-slate-50 dark:border-white/10 dark:text-white/60"
            >
              Cancel
            </button>
            <button
              type="submit"
              disabled={saving || hasFormErrors}
              style={{ background: accentGrad }}
              className="flex items-center gap-1.5 rounded-xl px-5 py-2 text-[12.5px] font-semibold text-white shadow-sm transition hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-50"
            >
              {saving && <FiRefreshCw className="animate-spin text-[12px]" />}
              {saving ? "Evaluating CVEs & Saving…" : initial ? "Save & Re-Verify Firmware" : "Add & Check Compliance"}
            </button>
          </div>
        </form>
      </div>
    </div>,
    document.body
  );
};

// ── Main Inventory Page ──────────────────────────────────────────────────────

const InventoryPage: React.FC = () => {
  const { currentColor } = useStateContext();
  const { t } = useLanguage();
  const { can } = useAuth();
  const navigate = useNavigate();
  const canManage = can("dashboard", "manage");

  const [items, setItems] = useState<DeviceInventoryDTO[]>([]);
  const [summary, setSummary] = useState<InventorySummaryDTO | null>(null);
  const [catalog, setCatalog] = useState<ProductCatalogItemDTO[]>([]);
  const [loading, setLoading] = useState(true);
  const [syncing, setSyncing] = useState(false);
  const [evaluating, setEvaluating] = useState(false);

  const [search, setSearch] = useState("");
  const [urgencyFilter, setUrgencyFilter] = useState<string>("all");
  const [typeFilter, setTypeFilter] = useState<string>("all");
  const [eolOnly, setEolOnly] = useState(false);

  const [expandedIds, setExpandedIds] = useState<Set<number>>(new Set());
  const [modalOpen, setModalOpen] = useState(false);
  const [editItem, setEditItem] = useState<DeviceInventoryDTO | null>(null);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const accentGrad = `linear-gradient(135deg, ${currentColor}, color-mix(in srgb, ${currentColor} 65%, #a855f7))`;

  const fetchAll = useCallback(async () => {
    setLoading(true);
    const [res, cat] = await Promise.all([
      ListInventoryDevices({
        search: search.trim() || undefined,
        urgency: urgencyFilter !== "all" ? urgencyFilter : undefined,
        component_type: typeFilter !== "all" ? typeFilter : undefined,
        eol_only: eolOnly || undefined,
      }),
      GetProductCatalog(),
    ]);
    if (res) {
      setItems(res.data ?? []);
      setSummary(res.summary);
    }
    setCatalog(cat);
    setLoading(false);
  }, [search, urgencyFilter, typeFilter, eolOnly]);

  useEffect(() => {
    void fetchAll();
  }, [fetchAll]);

  const toggleExpand = (id: number) => {
    setExpandedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const handleSyncOpenVAS = async () => {
    setSyncing(true);
    const res = await TriggerOpenVASInventorySync(false);
    setSyncing(false);
    if (!res) {
      message.error("Failed to sync from OpenVAS scan results");
      return;
    }
    message.success(`Synced ${res.synced} product/firmware entry(s) from OpenVAS results`);
    void fetchAll();
  };

  const handleReevaluate = async () => {
    setEvaluating(true);
    const res = await TriggerInventoryEvaluate();
    setEvaluating(false);
    if (!res) {
      message.error("Failed to re-evaluate inventory");
      return;
    }
    message.success(`Re-evaluated ${res.evaluated} device firmware entries against KEV/NVD/EOL`);
    void fetchAll();
  };

  const handleDelete = async (item: DeviceInventoryDTO) => {
    const ok = await DeleteInventoryDevice(item.id);
    if (ok) {
      message.success(`Removed ${item.vendor} ${item.product} from inventory`);
      void fetchAll();
    } else {
      message.error("Failed to delete inventory item");
    }
  };

  const handleCSVUpload = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;

    const reader = new FileReader();
    reader.onload = async (ev) => {
      const text = String(ev.target?.result ?? "");
      const lines = text
        .split(/\r?\n/)
        .map((l) => l.trim())
        .filter(Boolean);
      if (lines.length < 2) {
        message.warning("CSV file must include a header row and at least 1 data row");
        return;
      }

      // Format: host_ip,device_name,hardware_model,component_type,vendor,product,version
      const headers = lines[0].split(",").map((h) => h.trim().toLowerCase());
      const rows: DeviceInventoryInput[] = [];
      for (let i = 1; i < lines.length; i++) {
        const cols = lines[i].split(",").map((c) => c.trim());
        const obj: Record<string, string> = {};
        headers.forEach((h, idx) => {
          obj[h] = cols[idx] ?? "";
        });
        const vendor = obj["vendor"] || "";
        const product = obj["product"] || "";
        const version = obj["version"] || obj["firmware_version"] || "";
        if (!vendor || !product || !version) continue;
        rows.push({
          host_ip: obj["host_ip"] || obj["ip"] || "",
          device_name: obj["device_name"] || obj["hostname"] || "",
          hardware_model: obj["hardware_model"] || obj["model"] || "",
          component_type: obj["component_type"] || "firmware",
          vendor,
          product,
          version,
        });
      }

      if (rows.length === 0) {
        message.warning("No valid rows found. Expected columns: host_ip,device_name,hardware_model,component_type,vendor,product,version");
        return;
      }

      const res = await BulkImportInventory(rows);
      if (res) {
        message.success(`Imported & evaluated ${res.imported} firmware inventory item(s)`);
        void fetchAll();
      } else {
        message.error("CSV import failed");
      }
    };
    reader.readAsText(file);
  };

  return (
    <div className="w-full space-y-5">
      {/* Header Banner */}
      <div
        className="relative overflow-hidden rounded-[18px] bg-white/95 p-4 shadow-sm backdrop-blur sm:rounded-[22px] sm:p-6 dark:bg-[#0d0b1a]/90"
        style={{ border: `1px solid ${currentColor}30` }}
      >
        <div className="pointer-events-none absolute inset-0 overflow-hidden">
          <div
            className="absolute -top-12 right-10 h-40 w-40 rounded-full blur-3xl"
            style={{ backgroundColor: `${currentColor}1e` }}
          />
        </div>
        <div className="relative z-10 flex flex-wrap items-center justify-between gap-4">
          <div className="flex items-center gap-3 sm:gap-4">
            <div
              className="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl text-white shadow-lg sm:h-13 sm:w-13"
              style={{ background: accentGrad, boxShadow: `0 8px 24px -6px ${currentColor}50` }}
            >
              <FiCpu className="text-[20px] sm:text-[22px]" />
            </div>
            <div className="min-w-0">
              <p
                className="text-[10px] font-bold uppercase tracking-[0.16em] sm:text-[10.5px]"
                style={{ color: currentColor }}
              >
                {t("inventory.kicker")}
              </p>
              <h1 className="truncate text-[18px] font-bold text-slate-900 sm:text-[20px] dark:text-white/90">
                {t("inventory.title")}
              </h1>
              <p className="mt-0.5 text-[11px] text-slate-500 sm:text-[12px] dark:text-white/45">
                {t("inventory.subtitle")}
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {canManage && (
              <>
                <input
                  ref={fileInputRef}
                  type="file"
                  accept=".csv"
                  className="hidden"
                  onChange={handleCSVUpload}
                />
                <button
                  type="button"
                  onClick={() => fileInputRef.current?.click()}
                  title="CSV columns: host_ip,device_name,hardware_model,component_type,vendor,product,version"
                  className="flex items-center gap-1.5 rounded-xl border border-slate-200/80 bg-white px-3 py-2 text-[12px] font-semibold text-slate-700 transition hover:bg-slate-50 dark:border-white/10 dark:bg-white/5 dark:text-white/80"
                >
                  <FiUpload className="text-[12px]" /> {t("inventory.importCSV")}
                </button>
                <button
                  type="button"
                  onClick={() => void handleSyncOpenVAS()}
                  disabled={syncing}
                  className="flex items-center gap-1.5 rounded-xl border border-slate-200/80 bg-white px-3 py-2 text-[12px] font-semibold text-slate-700 transition hover:bg-slate-50 disabled:opacity-50 dark:border-white/10 dark:bg-white/5 dark:text-white/80"
                >
                  <FiRefreshCw className={`text-[12px] ${syncing ? "animate-spin" : ""}`} />
                  {t("inventory.syncOpenVAS")}
                </button>
                <button
                  type="button"
                  onClick={() => void handleReevaluate()}
                  disabled={evaluating}
                  className="flex items-center gap-1.5 rounded-xl border border-slate-200/80 bg-white px-3 py-2 text-[12px] font-semibold text-slate-700 transition hover:bg-slate-50 disabled:opacity-50 dark:border-white/10 dark:bg-white/5 dark:text-white/80"
                >
                  <FiZap className={`text-[12px] ${evaluating ? "animate-spin" : ""}`} />
                  {t("inventory.reevaluate")}
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setEditItem(null);
                    setModalOpen(true);
                  }}
                  style={{ background: accentGrad }}
                  className="flex items-center gap-1.5 rounded-xl px-3.5 py-2 text-[12px] font-semibold text-white shadow-sm transition hover:opacity-90"
                >
                  <FiPlus className="text-[13px]" /> {t("inventory.addDevice")}
                </button>
              </>
            )}
          </div>
        </div>
      </div>

      {/* KPI Summary Cards */}
      {summary && (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
          <div className="rounded-xl border border-slate-200/80 bg-white p-4 dark:border-white/8 dark:bg-[#0d0b1a]/80">
            <p className="text-[10.5px] font-bold uppercase tracking-wider text-slate-400 dark:text-white/40">
              {t("inventory.kpi.totalItems")}
            </p>
            <p className="mt-1 text-2xl font-extrabold text-slate-800 dark:text-white">
              {summary.total_items}
            </p>
            <p className="mt-0.5 text-[11px] text-slate-400 dark:text-white/35">
              Across {summary.total_hosts} host(s)
            </p>
          </div>

          <div className="rounded-xl border border-rose-200/80 bg-rose-50/50 p-4 dark:border-rose-500/25 dark:bg-rose-500/10">
            <p className="text-[10.5px] font-bold uppercase tracking-wider text-rose-600 dark:text-rose-300">
              {t("inventory.kpi.immediate")}
            </p>
            <p className="mt-1 text-2xl font-extrabold text-rose-700 dark:text-rose-200">
              {summary.immediate_count}
            </p>
            <p className="mt-0.5 text-[11px] text-rose-600/80 dark:text-rose-300/70">
              {summary.kev_affected_items} with CISA KEV
            </p>
          </div>

          <div className="rounded-xl border border-red-200/80 bg-red-50/40 p-4 dark:border-red-500/20 dark:bg-red-500/8">
            <p className="text-[10.5px] font-bold uppercase tracking-wider text-red-600 dark:text-red-300">
              {t("inventory.kpi.critical")}
            </p>
            <p className="mt-1 text-2xl font-extrabold text-red-700 dark:text-red-300">
              {summary.critical_count}
            </p>
            <p className="mt-0.5 text-[11px] text-red-500/80 dark:text-red-300/60">
              +{summary.high_count} High (30d SLA)
            </p>
          </div>

          <div className="rounded-xl border border-amber-200/80 bg-amber-50/40 p-4 dark:border-amber-500/20 dark:bg-amber-500/8">
            <p className="text-[10.5px] font-bold uppercase tracking-wider text-amber-700 dark:text-amber-300">
              {t("inventory.kpi.eol")}
            </p>
            <p className="mt-1 text-2xl font-extrabold text-amber-700 dark:text-amber-300">
              {summary.eol_count}
            </p>
            <p className="mt-0.5 text-[11px] text-amber-600/80 dark:text-amber-300/60">
              Unsupported firmware/OS cycle
            </p>
          </div>

          <div className="rounded-xl border border-emerald-200/80 bg-emerald-50/40 p-4 dark:border-emerald-500/20 dark:bg-emerald-500/8">
            <p className="text-[10.5px] font-bold uppercase tracking-wider text-emerald-700 dark:text-emerald-300">
              {t("inventory.kpi.complianceRate")}
            </p>
            <p className="mt-1 text-2xl font-extrabold text-emerald-700 dark:text-emerald-300">
              {summary.compliance_rate}%
            </p>
            <p className="mt-0.5 text-[11px] text-emerald-600/80 dark:text-emerald-300/60">
              {summary.compliant_count} fully compliant
            </p>
          </div>
        </div>
      )}

      {/* Filter Bar & Inventory Table */}
      <div className="overflow-hidden rounded-xl border border-slate-200/80 bg-white dark:border-white/8 dark:bg-[#0d0b1a]/80">
        <div className="flex flex-wrap items-center gap-3 border-b border-slate-100 px-5 py-3.5 dark:border-white/8">
          <div className="relative min-w-56 flex-1 sm:max-w-72">
            <FiSearch className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-[12.5px] text-slate-400" />
            <input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Search IP, device, vendor, product, CPE…"
              className="w-full rounded-lg border border-slate-200/80 bg-white py-2 pl-8 pr-3 text-[12px] text-slate-700 outline-none focus:border-blue-400 dark:border-white/10 dark:bg-white/5 dark:text-white/85"
            />
          </div>

          <div className="flex flex-wrap items-center gap-1.5">
            {(["all", "immediate", "critical", "high", "normal", "compliant"] as const).map((tier) => (
              <button
                key={tier}
                type="button"
                onClick={() => setUrgencyFilter(tier)}
                className={[
                  "rounded-full border px-2.5 py-1 text-[10.5px] font-semibold uppercase transition",
                  urgencyFilter === tier
                    ? "border-slate-800 bg-slate-800 text-white dark:border-white dark:bg-white dark:text-slate-900"
                    : "border-slate-200 text-slate-500 hover:border-slate-300 dark:border-white/10 dark:text-white/50",
                ].join(" ")}
              >
                {tier}
              </button>
            ))}
          </div>

          <div className="ml-auto flex items-center gap-2.5">
            <CustomSelect
              value={typeFilter}
              onChange={(val) => setTypeFilter(val)}
              searchable={false}
              className="w-40"
              menuAlign="right"
              options={[
                { value: "all", label: "All Types" },
                { value: "firmware", label: "Firmware" },
                { value: "os", label: "OS" },
                { value: "application", label: "Application" },
                { value: "hardware", label: "Hardware" },
              ]}
            />

            <label className="flex cursor-pointer select-none items-center gap-1.5 rounded-lg border border-slate-200/80 bg-slate-50/60 px-2.5 py-2 text-[11.5px] font-medium text-slate-600 dark:border-white/10 dark:bg-white/5 dark:text-white/65">
              <input
                type="checkbox"
                checked={eolOnly}
                onChange={(e) => setEolOnly(e.target.checked)}
                className="accent-amber-500"
              />
              EOL Only
            </label>
          </div>
        </div>

        {loading ? (
          <div className="flex flex-col items-center justify-center gap-2 py-16 text-slate-400">
            <FiRefreshCw className="animate-spin text-xl" />
            <span className="text-xs">Loading device & firmware inventory…</span>
          </div>
        ) : items.length === 0 ? (
          <div className="flex flex-col items-center justify-center gap-2 py-16 text-center">
            <FiCpu className="text-3xl text-slate-300 dark:text-white/20" />
            <p className="text-[13px] font-semibold text-slate-600 dark:text-white/60">
              No device or firmware entries found
            </p>
            <p className="max-w-md text-[11.5px] text-slate-400 dark:text-white/35">
              Click "Add Product / Firmware" to register firewalls, switches, or servers (e.g. FortiGate FortiOS, Dell OS10, Cisco IOS-XE), or click "Sync from OpenVAS" to populate from scan reports.
            </p>
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-220 text-left text-[12.5px]">
              <thead>
                <tr className="border-b border-slate-100 bg-slate-50/70 text-[10px] font-bold uppercase tracking-wider text-slate-400 dark:border-white/8 dark:bg-white/3 dark:text-white/35">
                  <th className="w-8 px-3 py-3" />
                  <th className="px-4 py-3">Device / Host IP</th>
                  <th className="px-4 py-3">Vendor & Product</th>
                  <th className="px-4 py-3">Installed Firmware</th>
                  <th className="px-4 py-3">Recommended Fix</th>
                  <th className="px-4 py-3">CVEs / KEV / EOL</th>
                  <th className="px-4 py-3">Patch Urgency & SLA</th>
                  <th className="px-4 py-3 text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100 dark:divide-white/6">
                {items.map((item) => {
                  const expanded = expandedIds.has(item.id);
                  const vulns = item.vulnerabilities ?? [];
                  return (
                    <React.Fragment key={item.id}>
                      <tr className="transition hover:bg-slate-50/70 dark:hover:bg-white/3">
                        <td className="px-3 py-3.5 text-center">
                          {vulns.length > 0 && (
                            <button
                              type="button"
                              onClick={() => toggleExpand(item.id)}
                              className="rounded p-1 text-slate-400 hover:bg-slate-100 dark:hover:bg-white/10"
                            >
                              {expanded ? <FiChevronDown /> : <FiChevronRight />}
                            </button>
                          )}
                        </td>

                        {/* Host / Device */}
                        <td className="px-4 py-3.5">
                          <div className="flex items-center gap-2">
                            {item.host_ip ? (
                              <button
                                type="button"
                                onClick={() => navigate(`/admin/host/${encodeURIComponent(item.host_ip)}`)}
                                className="font-mono font-bold text-blue-600 hover:underline dark:text-blue-400"
                              >
                                {item.host_ip}
                              </button>
                            ) : (
                              <span className="rounded bg-slate-100 px-2 py-0.5 text-[10.5px] font-semibold text-slate-600 dark:bg-white/10 dark:text-white/60">
                                Global Watchlist
                              </span>
                            )}
                            <span className="rounded border border-slate-200 px-1.5 py-0.5 text-[9.5px] font-semibold uppercase text-slate-500 dark:border-white/10 dark:text-white/45">
                              {item.component_type}
                            </span>
                          </div>
                          {(item.device_name || item.hardware_model) && (
                            <p className="mt-0.5 text-[11px] text-slate-500 dark:text-white/45">
                              {[item.device_name, item.hardware_model].filter(Boolean).join(" · ")}
                            </p>
                          )}
                        </td>

                        {/* Vendor & Product */}
                        <td className="px-4 py-3.5">
                          <div className="font-semibold capitalize text-slate-800 dark:text-white/90">
                            {item.vendor.replace(/_/g, " ")} · {item.product.replace(/_/g, " ")}
                          </div>
                          <div className="mt-0.5 truncate font-mono text-[10.5px] text-slate-400 dark:text-white/35" title={item.cpe23_uri}>
                            {item.cpe23_uri}
                          </div>
                        </td>

                        {/* Current Version */}
                        <td className="px-4 py-3.5">
                          {item.version ? (
                            <span className="inline-flex items-center rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 font-mono text-[12px] font-bold text-slate-800 dark:border-white/10 dark:bg-white/5 dark:text-white/90">
                              v{item.version}
                            </span>
                          ) : (
                            <span className="inline-flex items-center rounded-lg border border-dashed border-slate-200 px-2 py-0.5 text-[11px] text-slate-400 dark:border-white/10 dark:text-white/35">
                              Unknown version
                            </span>
                          )}
                        </td>

                        {/* Target Fix Version */}
                        <td className="px-4 py-3.5">
                          {item.target_fix_version ? (
                            <span className="inline-flex items-center gap-1 rounded-lg border border-emerald-200 bg-emerald-50 px-2.5 py-1 font-mono text-[11.5px] font-bold text-emerald-700 dark:border-emerald-500/30 dark:bg-emerald-500/10 dark:text-emerald-300">
                              <FiArrowRight className="text-[11px]" /> v{item.target_fix_version}+
                            </span>
                          ) : (
                            <span className="text-[11px] text-slate-400 dark:text-white/30">—</span>
                          )}
                        </td>

                        {/* CVEs / KEV / EOL */}
                        <td className="px-4 py-3.5">
                          <div className="flex flex-wrap items-center gap-1.5">
                            {item.vuln_count > 0 ? (
                              <button
                                type="button"
                                onClick={() => toggleExpand(item.id)}
                                className="inline-flex items-center gap-1 rounded-full border border-red-200 bg-red-50 px-2.5 py-0.5 text-[11px] font-bold text-red-700 dark:border-red-500/30 dark:bg-red-500/15 dark:text-red-300"
                              >
                                {item.vuln_count} CVE{item.vuln_count > 1 ? "s" : ""} (Risk {item.max_risk_score.toFixed(0)})
                              </button>
                            ) : (
                              <span className="inline-flex items-center gap-1 text-[11.5px] font-semibold text-emerald-600 dark:text-emerald-400">
                                <FiCheckCircle /> 0 CVEs
                              </span>
                            )}
                            {item.kev_count > 0 && (
                              <span className="inline-flex items-center gap-0.5 rounded-full bg-rose-600 px-2 py-0.5 text-[10px] font-extrabold text-white">
                                <FiZap className="text-[10px]" /> {item.kev_count} KEV
                              </span>
                            )}
                            {item.is_eol && (
                              <span className="inline-flex items-center gap-0.5 rounded-full border border-amber-300 bg-amber-100 px-2 py-0.5 text-[10px] font-bold text-amber-800 dark:border-amber-500/40 dark:bg-amber-500/20 dark:text-amber-200">
                                EOL
                              </span>
                            )}
                          </div>
                        </td>

                        {/* Patch Urgency & SLA */}
                        <td className="px-4 py-3.5">
                          <span
                            className={`inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-[10.5px] font-extrabold uppercase ${urgencyBadgeClass(
                              item.patch_urgency
                            )}`}
                          >
                            {item.patch_urgency === "immediate" && <FiAlertTriangle className="text-[11px]" />}
                            {item.patch_urgency === "compliant" && <FiCheckCircle className="text-[11px]" />}
                            {item.patch_urgency}
                          </span>
                          <p className="mt-1 flex items-center gap-1 text-[11px] text-slate-500 dark:text-white/45">
                            <FiClock className="text-[10px]" />
                            {urgencyGuidance(item.patch_urgency, item.patch_due_date)}
                          </p>
                        </td>

                        {/* Actions */}
                        <td className="px-4 py-3.5 text-right">
                          {canManage && (
                            <div className="flex items-center justify-end gap-1.5">
                              <button
                                type="button"
                                title="Update Firmware Version / Edit"
                                onClick={() => {
                                  setEditItem(item);
                                  setModalOpen(true);
                                }}
                                className="grid h-7 w-7 place-items-center rounded-lg border border-blue-200 bg-blue-50 text-blue-600 hover:bg-blue-100 dark:border-blue-500/25 dark:bg-blue-500/10 dark:text-blue-300"
                              >
                                <FiEdit2 className="text-[12px]" />
                              </button>
                              <button
                                type="button"
                                title="Delete"
                                onClick={() => void handleDelete(item)}
                                className="grid h-7 w-7 place-items-center rounded-lg border border-red-200 bg-red-50 text-red-600 hover:bg-red-100 dark:border-red-500/25 dark:bg-red-500/10 dark:text-red-300"
                              >
                                <FiTrash2 className="text-[12px]" />
                              </button>
                            </div>
                          )}
                        </td>
                      </tr>

                      {/* Expanded CVE Breakdown */}
                      {expanded && vulns.length > 0 && (
                        <tr className="bg-slate-50/80 dark:bg-white/2">
                          <td colSpan={8} className="px-6 py-4">
                            <div className="rounded-xl border border-slate-200/80 bg-white p-4 dark:border-white/10 dark:bg-[#12101f]">
                              <div className="mb-2.5 flex items-center justify-between">
                                <h4 className="flex items-center gap-2 text-[12px] font-bold text-slate-800 dark:text-white/90">
                                  <FiShield className="text-rose-500" />
                                  Matched Vulnerabilities Affecting {item.vendor} {item.product} v{item.version}
                                </h4>
                                <button
                                  type="button"
                                  onClick={() => navigate("/admin/remediation")}
                                  className="text-[11px] font-semibold text-blue-600 hover:underline dark:text-blue-400"
                                >
                                  View Linked Remediation Tasks →
                                </button>
                              </div>
                              <div className="space-y-2">
                                {vulns.map((v) => (
                                  <div
                                    key={v.id || v.cve_id}
                                    className="flex flex-wrap items-start justify-between gap-3 rounded-lg border border-slate-100 p-3 dark:border-white/8"
                                  >
                                    <div className="min-w-0 flex-1">
                                      <div className="flex flex-wrap items-center gap-2">
                                        <span className="font-mono text-[12px] font-bold text-slate-900 dark:text-white">
                                          {v.cve_id}
                                        </span>
                                        <span
                                          className={`rounded-full border px-2 py-0.5 text-[10px] font-bold uppercase ${urgencyBadgeClass(
                                            v.urgency_tier
                                          )}`}
                                        >
                                          {v.urgency_tier} · SLA {v.sla_days}d
                                        </span>
                                        <span className="rounded bg-slate-100 px-2 py-0.5 text-[10.5px] font-semibold text-slate-700 dark:bg-white/10 dark:text-white/75">
                                          CVSS {v.cvss_score.toFixed(1)} · Risk {v.composite_risk_score.toFixed(1)}
                                        </span>
                                        {v.is_kev && (
                                          <span className="rounded bg-rose-600 px-2 py-0.5 text-[10px] font-bold text-white">
                                            CISA KEV {v.is_ransomware ? "· RANSOMWARE" : ""}
                                          </span>
                                        )}
                                        {v.has_exploit && (
                                          <span className="rounded bg-purple-100 px-2 py-0.5 text-[10px] font-bold text-purple-700 dark:bg-purple-500/20 dark:text-purple-300">
                                            PUBLIC EXPLOIT
                                          </span>
                                        )}
                                        {v.affected_version_range && (
                                          <span className="font-mono text-[10.5px] text-slate-500 dark:text-white/45">
                                            Affected: {v.affected_version_range}
                                          </span>
                                        )}
                                      </div>
                                      <p className="mt-1 text-[11.5px] text-slate-600 dark:text-white/65">
                                        {v.vuln_name}
                                      </p>
                                      {v.solution && (
                                        <p className="mt-1 text-[11px] font-medium text-emerald-700 dark:text-emerald-300">
                                          Fix: {v.solution}
                                        </p>
                                      )}
                                    </div>
                                    {v.fixed_version && (
                                      <div className="shrink-0 text-right">
                                        <span className="block text-[10px] uppercase text-slate-400">Patch To</span>
                                        <span className="font-mono text-[12px] font-bold text-emerald-600 dark:text-emerald-400">
                                          v{v.fixed_version}+
                                        </span>
                                      </div>
                                    )}
                                  </div>
                                ))}
                              </div>
                            </div>
                          </td>
                        </tr>
                      )}
                    </React.Fragment>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {modalOpen && (
        <InventoryFormModal
          initial={editItem}
          catalog={catalog}
          currentColor={currentColor}
          accentGrad={accentGrad}
          onClose={() => {
            setModalOpen(false);
            setEditItem(null);
          }}
          onSaved={() => {
            setModalOpen(false);
            setEditItem(null);
            void fetchAll();
          }}
        />
      )}
    </div>
  );
};

export default InventoryPage;
