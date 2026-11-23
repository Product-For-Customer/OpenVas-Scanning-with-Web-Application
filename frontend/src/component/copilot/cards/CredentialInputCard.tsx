import React, { useState } from "react";
import { FiShield, FiLock, FiEye, FiEyeOff, FiCheckCircle, FiKey, FiAlertCircle } from "react-icons/fi";
import { saveZeroKnowledgeCredential, type CredentialInputCardData } from "../../../services/copilot";
import type { GMPCredentialType } from "../../../services/gmp";

interface Props {
  data: CredentialInputCardData;
  onSuccess: (cred: { id: string; name: string; login: string }) => void;
}

export const CredentialInputCard: React.FC<Props> = ({ data, onSuccess }) => {
  const initialType: GMPCredentialType = data.type === "key" || data.type === "usk" ? "usk" : (data.type === "snmp" ? "snmp" : "up");
  const [credType, setCredType] = useState<GMPCredentialType>(initialType);
  const [name, setName] = useState(data.default_name || (data.target_host ? `ssh-${data.target_host}` : "scan-credential"));
  const [login, setLogin] = useState(data.default_user || "root");
  const [password, setPassword] = useState("");
  const [privateKey, setPrivateKey] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [savedCred, setSavedCred] = useState<{ id: string; name: string } | null>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) {
      setError("กรุณาระบุชื่อ Credential");
      return;
    }
    if ((credType === "up" || credType === "usk") && !login.trim()) {
      setError("กรุณาระบุชื่อ Login/Username");
      return;
    }

    setLoading(true);
    setError(null);

    try {
      const res = await saveZeroKnowledgeCredential({
        name: name.trim(),
        type: credType,
        login: login.trim(),
        password: password,
        private_key: credType === "usk" ? privateKey : undefined,
        comment: `Created via ARGUS Zero-Knowledge Copilot (${data.target_host || "auto"})`,
      });

      setSavedCred({ id: res.id, name: name.trim() });
      window.dispatchEvent(new CustomEvent("argus:refresh-data", { detail: { action: "save_credential" } }));
      window.dispatchEvent(new CustomEvent("argus:refresh-creds", { detail: { action: "save_credential" } }));
      onSuccess({ id: res.id, name: name.trim(), login: login.trim() });
    } catch (err: any) {
      console.error(err);
      setError(err?.response?.data?.error || err?.message || "บันทึก Credential ไม่สำเร็จ");
    } finally {
      setLoading(false);
    }
  };

  if (savedCred) {
    return (
      <div className="my-3 rounded-2xl border border-emerald-200 dark:border-emerald-400/30 bg-emerald-50/90 dark:bg-emerald-950/25 p-4 text-emerald-900 dark:text-emerald-100 shadow-sm backdrop-blur-xl">
        <div className="flex items-center gap-2.5 font-bold text-[13.5px] text-emerald-700 dark:text-emerald-300">
          <FiCheckCircle className="text-xl shrink-0" />
          <span>บันทึก Credential แบบ Zero-Knowledge เรียบร้อยแล้ว</span>
        </div>
        <div className="mt-2.5 text-[12.5px] text-emerald-800 dark:text-emerald-200/90 space-y-1.5">
          <div><span className="opacity-75">ชื่อ:</span> <strong>{savedCred.name}</strong></div>
          <div><span className="opacity-75">ID:</span> <code className="bg-emerald-100 dark:bg-emerald-900/40 border border-emerald-300 dark:border-emerald-500/20 px-1.5 py-0.5 rounded text-[11.5px] font-mono">{savedCred.id}</code></div>
          <div className="text-[11.5px] text-emerald-700 dark:text-emerald-300 font-mono mt-1.5 flex items-center gap-1.5">
            <FiLock className="text-xs" /> รหัสผ่านถูกเข้ารหัสลง OpenVAS ภายในโฮสต์นี้โดยตรง ไม่ผ่าน Cloud AI 100%
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="my-3 overflow-hidden rounded-2xl border border-sky-200 dark:border-blue-400/30 bg-white dark:bg-gradient-to-b dark:from-blue-950/30 dark:via-slate-900/60 dark:to-slate-950/80 shadow-md dark:shadow-[0_8px_32px_rgba(59,130,246,0.18)] backdrop-blur-xl relative">
      {/* Specular accent line */}
      <div className="absolute top-0 inset-x-0 h-0.5 bg-gradient-to-r from-sky-300 via-indigo-300 to-emerald-300 dark:from-transparent dark:via-blue-400/40 dark:to-transparent" />

      {/* Header Banner */}
      <div className="flex items-center justify-between border-b border-sky-100 dark:border-white/10 bg-sky-50/70 dark:bg-white/[0.04] px-4 py-3 backdrop-blur-md">
        <div className="flex items-center gap-2 text-[12px] font-bold uppercase tracking-wider text-sky-700 dark:text-blue-300">
          <FiShield className="text-sm text-sky-600 dark:text-blue-400" />
          <span>Zero-Knowledge Credential Vault</span>
        </div>
        <span className="inline-flex items-center gap-1 rounded-full bg-sky-100 dark:bg-blue-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-sky-800 dark:text-blue-200 border border-sky-200 dark:border-blue-400/30">
          <FiLock className="text-[10px]" /> Local Only
        </span>
      </div>

      <form onSubmit={handleSubmit} className="p-4 space-y-3.5 text-[13px]">
        <div>
          <div className="font-bold text-slate-800 dark:text-white text-[14px]">{data.title}</div>
          <p className="mt-1 text-[12px] text-slate-600 dark:text-slate-300/90 leading-relaxed">
            {data.description || "รหัสผ่านจะถูกส่งตรงไปยังเซิร์ฟเวอร์ OpenVAS ภายในเพื่อบันทึก และจะไม่ส่งไปยัง Cloud LLM เด็ดขาด"}
          </p>
        </div>

        {/* Type Tabs */}
        <div className="grid grid-cols-2 gap-1 rounded-xl bg-slate-100 dark:bg-white/[0.04] p-1 border border-slate-200/80 dark:border-white/10">
          <button
            type="button"
            onClick={() => setCredType("up")}
            className={`rounded-lg py-1.5 text-center text-[12px] font-semibold transition-all ${
              credType === "up"
                ? "bg-gradient-to-r from-sky-500 to-indigo-600 text-white shadow-sm"
                : "text-slate-600 dark:text-slate-300 hover:text-slate-900 dark:hover:text-white"
            }`}
          >
            Username & Password
          </button>
          <button
            type="button"
            onClick={() => setCredType("usk")}
            className={`rounded-lg py-1.5 text-center text-[12px] font-semibold transition-all ${
              credType === "usk"
                ? "bg-gradient-to-r from-sky-500 to-indigo-600 text-white shadow-sm"
                : "text-slate-600 dark:text-slate-300 hover:text-slate-900 dark:hover:text-white"
            }`}
          >
            SSH Private Key
          </button>
        </div>

        {/* Credential Name */}
        <div>
          <label className="block text-[12px] font-semibold text-slate-700 dark:text-slate-200 mb-1">
            ชื่อ Credential อ้างอิง
          </label>
          <input
            type="text"
            value={name}
            onChange={(e) => setName(e.target.value)}
            className="w-full rounded-xl border border-slate-200 dark:border-white/15 bg-slate-50 dark:bg-white/[0.05] hover:bg-white dark:hover:bg-white/[0.08] px-3.5 py-2 text-[13px] text-slate-800 dark:text-white placeholder-slate-400 focus:border-sky-400 focus:bg-white dark:focus:bg-white/[0.09] focus:outline-none focus:ring-2 focus:ring-sky-400/25 transition"
            placeholder="เช่น ssh-prod-server"
            required
          />
        </div>

        {/* Username */}
        <div>
          <label className="block text-[12px] font-semibold text-slate-700 dark:text-slate-200 mb-1">
            Username / Login
          </label>
          <div className="relative">
            <span className="absolute inset-y-0 left-0 flex items-center pl-3 pointer-events-none text-slate-400">
              <FiKey className="text-xs" />
            </span>
            <input
              type="text"
              value={login}
              onChange={(e) => setLogin(e.target.value)}
              className="w-full rounded-xl border border-slate-200 dark:border-white/15 bg-slate-50 dark:bg-white/[0.05] hover:bg-white dark:hover:bg-white/[0.08] pl-9 pr-3.5 py-2 text-[13px] text-slate-800 dark:text-white placeholder-slate-400 focus:border-sky-400 focus:bg-white dark:focus:bg-white/[0.09] focus:outline-none focus:ring-2 focus:ring-sky-400/25 transition"
              placeholder="root, admin หรือ scanuser"
              required
            />
          </div>
        </div>

        {/* Password or Private Key */}
        {credType === "up" ? (
          <div>
            <label className="block text-[12px] font-semibold text-slate-700 dark:text-slate-200 mb-1">
              รหัสผ่าน (Password)
            </label>
            <div className="relative">
              <span className="absolute inset-y-0 left-0 flex items-center pl-3 pointer-events-none text-slate-400">
                <FiLock className="text-xs" />
              </span>
              <input
                type={showPassword ? "text" : "password"}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                className="w-full rounded-xl border border-slate-200 dark:border-white/15 bg-slate-50 dark:bg-white/[0.05] hover:bg-white dark:hover:bg-white/[0.08] pl-9 pr-10 py-2 text-[13px] text-slate-800 dark:text-white placeholder-slate-400 focus:border-sky-400 focus:bg-white dark:focus:bg-white/[0.09] focus:outline-none focus:ring-2 focus:ring-sky-400/25 transition font-mono"
                placeholder="••••••••••••"
                required
              />
              <button
                type="button"
                onClick={() => setShowPassword(!showPassword)}
                className="absolute inset-y-0 right-0 flex items-center pr-3 text-slate-400 hover:text-slate-700 dark:hover:text-white transition"
              >
                {showPassword ? <FiEyeOff className="text-sm" /> : <FiEye className="text-sm" />}
              </button>
            </div>
          </div>
        ) : (
          <div>
            <label className="block text-[12px] font-semibold text-slate-700 dark:text-slate-200 mb-1">
              SSH Private Key (PEM format)
            </label>
            <textarea
              rows={4}
              value={privateKey}
              onChange={(e) => setPrivateKey(e.target.value)}
              className="w-full rounded-xl border border-slate-200 dark:border-white/15 bg-slate-50 dark:bg-white/[0.05] hover:bg-white dark:hover:bg-white/[0.08] p-3 text-[12px] text-slate-800 dark:text-white font-mono placeholder-slate-400 focus:border-sky-400 focus:bg-white dark:focus:bg-white/[0.09] focus:outline-none focus:ring-2 focus:ring-sky-400/25 transition"
              placeholder="-----BEGIN OPENSSH PRIVATE KEY-----&#10;..."
              required
            />
          </div>
        )}

        {error && (
          <div className="flex items-center gap-2 rounded-xl bg-rose-50 dark:bg-red-950/40 border border-rose-200 dark:border-red-500/30 p-2.5 text-[12px] text-rose-700 dark:text-red-200">
            <FiAlertCircle className="shrink-0 text-sm text-rose-500 dark:text-red-400" />
            <span>{error}</span>
          </div>
        )}

        {/* Submit Button */}
        <div className="pt-1.5">
          <button
            type="submit"
            disabled={loading}
            className="w-full flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-sky-500 to-indigo-600 px-4 py-2.5 text-[13px] font-semibold text-white shadow-md hover:from-sky-600 hover:to-indigo-700 focus:outline-none focus:ring-2 focus:ring-sky-400 disabled:opacity-50 transition-all duration-200 hover:scale-[1.01] active:scale-[0.99]"
          >
            {loading ? (
              <span className="inline-block h-3.5 w-3.5 animate-spin rounded-full border-2 border-solid border-white border-r-transparent" />
            ) : (
              <FiShield className="text-sm" />
            )}
            <span>บันทึก Credential อย่างปลอดภัยและดำเนินการต่อ</span>
          </button>
        </div>
      </form>
    </div>
  );
};
