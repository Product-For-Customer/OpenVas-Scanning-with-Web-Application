import { baseApi } from "./api";

export type PatchUrgencyTier = "immediate" | "critical" | "high" | "normal" | "compliant";
export type ComplianceStatusValue = "compliant" | "warning" | "non_compliant";
export type InventoryComponentType = "firmware" | "os" | "application" | "hardware";

export type InventoryVulnerabilityDTO = {
  id: number;
  inventory_id: number;
  host_ip: string;
  cve_id: string;
  vuln_name: string;
  description: string;
  match_source: "openvas_scan" | "local_kev" | "nvd_cpe" | string;
  affected_version_range: string;
  fixed_version: string;
  cvss_score: number;
  severity_label: string;
  epss_score: number;
  is_kev: boolean;
  is_ransomware: boolean;
  has_exploit: boolean;
  maturity_score: number;
  composite_risk_score: number;
  urgency_tier: PatchUrgencyTier;
  sla_days: number;
  due_date: string | null;
  solution: string;
  remediation_id: number | null;
};

export type DeviceInventoryDTO = {
  id: number;
  inventory_key: string;
  host_ip: string;
  hostname: string;
  device_name: string;
  hardware_model: string;
  serial_number: string;
  component_type: InventoryComponentType;
  vendor: string;
  product: string;
  version: string;
  target_fix_version: string;
  cpe23_uri: string;
  eol_slug: string;
  is_eol: boolean;
  eol_date: string | null;
  latest_cycle_version: string;
  source: "manual" | "csv_import" | "openvas_auto" | string;
  notes: string;
  vuln_count: number;
  critical_count: number;
  high_count: number;
  kev_count: number;
  exploit_count: number;
  max_cvss: number;
  max_epss: number;
  max_risk_score: number;
  patch_urgency: PatchUrgencyTier;
  sla_days: number;
  patch_due_date: string | null;
  compliance_status: ComplianceStatusValue;
  last_checked_at: string;
  updated_at: string;
  vulnerabilities?: InventoryVulnerabilityDTO[];
};

export type InventorySummaryDTO = {
  total_items: number;
  total_hosts: number;
  immediate_count: number;
  critical_count: number;
  high_count: number;
  normal_count: number;
  compliant_count: number;
  eol_count: number;
  kev_affected_items: number;
  overdue_count: number;
  compliance_rate: number;
};

export type ProductCatalogItemDTO = {
  id: string;
  label: string;
  component_type: InventoryComponentType;
  cpe_part: string;
  vendor: string;
  product: string;
  eol_slug: string;
  sample_version: string;
  category: string;
};

export type DeviceInventoryInput = {
  host_ip?: string;
  hostname?: string;
  device_name?: string;
  hardware_model?: string;
  serial_number?: string;
  component_type?: string;
  vendor: string;
  product: string;
  version: string;
  target_fix_version?: string;
  cpe23_uri?: string;
  eol_slug?: string;
  eol_date?: string | null;
  notes?: string;
};

export type InventoryListResponse = {
  data: DeviceInventoryDTO[];
  total: number;
  summary: InventorySummaryDTO;
};

export const GetInventorySummary = async (): Promise<InventorySummaryDTO | null> => {
  try {
    const res = await baseApi.get("/inventory/summary");
    return (res.data?.data ?? res.data) as InventorySummaryDTO;
  } catch (e) {
    console.error("GetInventorySummary error:", e);
    return null;
  }
};

export const GetProductCatalog = async (): Promise<ProductCatalogItemDTO[]> => {
  try {
    const res = await baseApi.get("/inventory/catalog");
    const d = res.data?.data ?? res.data;
    return Array.isArray(d) ? d : [];
  } catch (e) {
    console.error("GetProductCatalog error:", e);
    return [];
  }
};

export const ListInventoryDevices = async (params?: {
  search?: string;
  urgency?: string;
  compliance_status?: string;
  component_type?: string;
  host_ip?: string;
  eol_only?: boolean;
}): Promise<InventoryListResponse | null> => {
  try {
    const res = await baseApi.get("/inventory/devices", { params });
    return res.data as InventoryListResponse;
  } catch (e) {
    console.error("ListInventoryDevices error:", e);
    return null;
  }
};

export const CreateInventoryDevice = async (
  input: DeviceInventoryInput
): Promise<DeviceInventoryDTO | null> => {
  try {
    const res = await baseApi.post("/inventory/devices", input);
    return (res.data?.data ?? res.data) as DeviceInventoryDTO;
  } catch (e) {
    console.error("CreateInventoryDevice error:", e);
    return null;
  }
};

export const UpdateInventoryDevice = async (
  id: number,
  input: Partial<DeviceInventoryInput>
): Promise<DeviceInventoryDTO | null> => {
  try {
    const res = await baseApi.patch(`/inventory/devices/${id}`, input);
    return (res.data?.data ?? res.data) as DeviceInventoryDTO;
  } catch (e) {
    console.error("UpdateInventoryDevice error:", e);
    return null;
  }
};

export const DeleteInventoryDevice = async (id: number): Promise<boolean> => {
  try {
    await baseApi.delete(`/inventory/devices/${id}`);
    return true;
  } catch (e) {
    console.error("DeleteInventoryDevice error:", e);
    return false;
  }
};

export const BulkImportInventory = async (
  items: DeviceInventoryInput[]
): Promise<{ imported: number; summary: InventorySummaryDTO } | null> => {
  try {
    const res = await baseApi.post("/inventory/import", { items });
    return res.data;
  } catch (e) {
    console.error("BulkImportInventory error:", e);
    return null;
  }
};

export const TriggerOpenVASInventorySync = async (
  overwrite = false
): Promise<{ synced: number; summary: InventorySummaryDTO } | null> => {
  try {
    const res = await baseApi.post("/inventory/sync-openvas", null, {
      params: overwrite ? { overwrite: "true" } : undefined,
    });
    return res.data;
  } catch (e) {
    console.error("TriggerOpenVASInventorySync error:", e);
    return null;
  }
};

export const TriggerInventoryEvaluate = async (): Promise<{
  evaluated: number;
  summary: InventorySummaryDTO;
} | null> => {
  try {
    const res = await baseApi.post("/inventory/evaluate");
    return res.data;
  } catch (e) {
    console.error("TriggerInventoryEvaluate error:", e);
    return null;
  }
};
