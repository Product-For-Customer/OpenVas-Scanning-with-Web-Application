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
      <div className="my-3 rounded-xl border border-emerald-500/30 bg-emerald-950/20 p-4 text-emerald-200">
        <div className="flex items-center gap-2.5 font-semibold text-emerald-300">
          <FiCheckCircle className="text-xl shrink-0" />
          <span>บันทึก Credential แบบ Zero-Knowledge เรียบร้อยแล้ว</span>
        </div>
        <div className="mt-2 text-xs text-emerald-300/80 space-y-1">
          <div><span className="opacity-70">ชื่อ:</span> {savedCred.name}</div>
          <div><span className="opacity-70">ID:</span> <code className="bg-emerald-900/40 px-1 py-0.5 rounded text-[11px]">{savedCred.id}</code></div>
          <div className="text-[11px] text-emerald-400 font-mono mt-1">
            🔒 รหัสผ่านถูกเข้ารหัสลง OpenVAS บนโฮสต์นี้โดยตรง ปลอดภัย 100%
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="my-3 overflow-hidden rounded-xl border border-blue-500/30 bg-slate-900/90 shadow-xl backdrop-blur-md">
      {/* Header Banner */}
      <div className="flex items-center justify-between border-b border-slate-800 bg-gradient-to-r from-blue-950/60 to-slate-900 px-4 py-2.5">
        <div className="flex items-center gap-2 text-xs font-semibold uppercase tracking-wider text-blue-400">
          <FiShield className="text-sm" />
          <span>Zero-Knowledge Credential Vault</span>
        </div>
        <span className="inline-flex items-center gap-1 rounded-full bg-blue-500/10 px-2 py-0.5 text-[10px] font-medium text-blue-300 border border-blue-500/20">
          <FiLock className="text-[10px]" /> Local Only
        </span>
      </div>

      <form onSubmit={handleSubmit} className="p-4 space-y-3 text-xs">
        <div>
          <div className="font-medium text-slate-200">{data.title}</div>
          <p className="mt-0.5 text-[11px] text-slate-400 leading-relaxed">
            {data.description || "รหัสผ่านจะถูกส่งตรงไปยังเซิร์ฟเวอร์ OpenVAS ภายในเพื่อบันทึก และจะไม่ส่งไปยัง Cloud LLM เด็ดขาด"}
          </p>
        </div>

        {/* Type Tabs */}
        <div className="grid grid-cols-2 gap-1 rounded-lg bg-slate-950/60 p-1 border border-slate-800">
          <button
            type="button"
            onClick={() => setCredType("up")}
            className={`rounded-md py-1.5 text-center text-[11px] font-medium transition ${
              credType === "up" ? "bg-blue-600 text-white shadow" : "text-slate-400 hover:text-slate-200"
            }`}
          >
            Username & Password
          </button>
          <button
            type="button"
            onClick={() => setCredType("usk")}
            className={`rounded-md py-1.5 text-center text-[11px] font-medium transition ${
              credType === "usk" ? "bg-blue-600 text-white shadow" : "text-slate-400 hover:text-slate-200"
            }`}
          >
            SSH Private Key
          </button>
        </div>

        {/* Credential Name */}
        <div>
          <label className="block text-[11px] font-medium text-slate-300 mb-1">
            ชื่อ Credential อ้างอิง
          </label>
          <input
            type="text"
            value={name}
            onChange={(e) => setName(e.target.value)}
            className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-xs text-slate-100 placeholder-slate-500 focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500"
            placeholder="เช่น ssh-prod-server"
            required
          />
        </div>

        {/* Username */}
        <div>
          <label className="block text-[11px] font-medium text-slate-300 mb-1">
            Username / Login
          </label>
          <div className="relative">
            <span className="absolute inset-y-0 left-0 flex items-center pl-2.5 pointer-events-none text-slate-500">
              <FiKey className="text-xs" />
            </span>
            <input
              type="text"
              value={login}
              onChange={(e) => setLogin(e.target.value)}
              className="w-full rounded-lg border border-slate-700 bg-slate-950 pl-8 pr-3 py-1.5 text-xs text-slate-100 placeholder-slate-500 focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500"
              placeholder="root, admin หรือ scanuser"
              required
            />
          </div>
        </div>

        {/* Password or Private Key */}
        {credType === "up" ? (
          <div>
            <label className="block text-[11px] font-medium text-slate-300 mb-1">
              รหัสผ่าน (Password)
            </label>
            <div className="relative">
              <span className="absolute inset-y-0 left-0 flex items-center pl-2.5 pointer-events-none text-slate-500">
                <FiLock className="text-xs" />
              </span>
              <input
                type={showPassword ? "text" : "password"}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                className="w-full rounded-lg border border-slate-700 bg-slate-950 pl-8 pr-9 py-1.5 text-xs text-slate-100 placeholder-slate-500 focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500 font-mono"
                placeholder="••••••••••••"
                required
              />
              <button
                type="button"
                onClick={() => setShowPassword(!showPassword)}
                className="absolute inset-y-0 right-0 flex items-center pr-2.5 text-slate-400 hover:text-slate-200"
              >
                {showPassword ? <FiEyeOff className="text-xs" /> : <FiEye className="text-xs" />}
              </button>
            </div>
          </div>
        ) : (
          <div>
            <label className="block text-[11px] font-medium text-slate-300 mb-1">
              SSH Private Key (PEM format)
            </label>
            <textarea
              rows={4}
              value={privateKey}
              onChange={(e) => setPrivateKey(e.target.value)}
              className="w-full rounded-lg border border-slate-700 bg-slate-950 p-2 text-[11px] text-slate-100 font-mono placeholder-slate-600 focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500"
              placeholder="-----BEGIN OPENSSH PRIVATE KEY-----&#10;..."
              required
            />
          </div>
        )}

        {error && (
          <div className="flex items-center gap-1.5 rounded-md bg-red-950/40 border border-red-500/30 p-2 text-[11px] text-red-300">
            <FiAlertCircle className="shrink-0 text-sm" />
            <span>{error}</span>
          </div>
        )}

        {/* Submit Button */}
        <div className="pt-1">
          <button
            type="submit"
            disabled={loading}
            className="w-full flex items-center justify-center gap-2 rounded-lg bg-gradient-to-r from-blue-600 to-indigo-600 px-4 py-2 text-xs font-medium text-white shadow-md hover:from-blue-500 hover:to-indigo-500 focus:outline-none focus:ring-2 focus:ring-blue-500 disabled:opacity-50 transition"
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
