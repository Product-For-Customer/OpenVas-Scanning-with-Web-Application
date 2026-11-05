import React, { useCallback, useEffect, useRef, useState } from "react";
import OverallSeverity from "./OverallSeverity";
import GraphComparision from "./GraphComparision";
import AverageVulnerability from "./Average";
import DonutVulnerability from "./Donut";
import TopVulnerability from "./Total";
import {
  ListVulnerability,
  type VulnerabilityLevelDTO,
} from "../../services";

const DashboardIndex: React.FC = () => {
  const [vulnerabilityData, setVulnerabilityData] = useState<
    VulnerabilityLevelDTO[]
  >([]);
  const [loading, setLoading] = useState<boolean>(true);

  const hasFetchedRef = useRef(false);
  const isFetchingRef = useRef(false);
  const isMountedRef = useRef(false);

  useEffect(() => {
    isMountedRef.current = true;

    return () => {
      isMountedRef.current = false;
    };
  }, []);

  const fetchData = useCallback(async () => {
    if (isFetchingRef.current) return;

    try {
      isFetchingRef.current = true;

      if (isMountedRef.current) {
        setLoading(true);
      }

      const res = await ListVulnerability();

      if (!isMountedRef.current) return;

      setVulnerabilityData(Array.isArray(res) ? res : []);
    } catch (error) {
      console.error("Failed to load vulnerability data:", error);

      if (!isMountedRef.current) return;

      setVulnerabilityData([]);
    } finally {
      if (isMountedRef.current) {
        setLoading(false);
      }
      isFetchingRef.current = false;
    }
  }, []);

  useEffect(() => {
    if (hasFetchedRef.current) return;
    hasFetchedRef.current = true;
    void fetchData();
  }, [fetchData]);

  useEffect(() => {
    const handleAutoRefresh = () => {
      void fetchData();
    };
    window.addEventListener("argus:refresh-data", handleAutoRefresh);
    return () => {
      window.removeEventListener("argus:refresh-data", handleAutoRefresh);
    };
  }, [fetchData]);

  return (
    <div className="relative isolate z-0 w-full overflow-visible">
      <div className="relative z-20 mb-4 sm:mb-5">
        <OverallSeverity vulnerabilityData={vulnerabilityData} loading={loading} />
      </div>

      <div className="relative z-0 mb-4 sm:mb-5">
        <GraphComparision />
      </div>

      <div className="relative z-0 mb-4 grid grid-cols-1 gap-4 sm:gap-5 md:grid-cols-2 xl:grid-cols-12 xl:auto-rows-fr xl:items-stretch">
        <div className="flex h-full min-h-0 w-full md:col-span-2 xl:col-span-4">
          <TopVulnerability
            vulnerabilityData={vulnerabilityData}
            loading={loading}
          />
        </div>

        <div className="flex h-full min-h-0 w-full md:col-span-1 xl:col-span-4">
          <DonutVulnerability
            vulnerabilityData={vulnerabilityData}
            loading={loading}
          />
        </div>

        <div className="flex h-full min-h-0 w-full md:col-span-1 xl:col-span-4">
          <AverageVulnerability />
        </div>
      </div>
    </div>
  );
};

export default DashboardIndex;