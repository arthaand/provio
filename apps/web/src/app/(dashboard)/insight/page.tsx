"use client";
import React, { useState, useEffect, useMemo, useRef } from 'react';
import { useAuth } from '@/features/insight/auth-context';
import { useRouter } from 'next/navigation';
import html2canvas from 'html2canvas';
import Topbar from '@/features/insight/components/Topbar';
import { useLocale } from '@/lib/i18n';
import {
  DateRangeSelect,
  dateRangeBounds,
  dateRangeLabel,
  monthsOf,
  toLocalDateKey,
  type DateRangeValue,
} from '@/components/enterprise/date-range-filter';


// --- Placeholder Icons ---
const IconDollar = () => <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><line x1="12" y1="1" x2="12" y2="23"></line><path d="M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6"></path></svg>;
const IconBox = () => <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><rect x="3" y="3" width="18" height="18" rx="2" ry="2"></rect><line x1="3" y1="9" x2="21" y2="9"></line><line x1="9" y1="21" x2="9" y2="9"></line></svg>;
const IconCart = () => <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><circle cx="9" cy="21" r="1"></circle><circle cx="20" cy="21" r="1"></circle><path d="M1 1h4l2.68 13.39a2 2 0 0 0 2 1.61h9.72a2 2 0 0 0 2-1.61L23 6H6"></path></svg>;
const IconUsers = () => <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2"></path><circle cx="9" cy="7" r="4"></circle><path d="M23 21v-2a4 4 0 0 0-3-3.87"></path><path d="M16 3.13a4 4 0 0 1 0 7.75"></path></svg>;
const IconPercent = () => <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><line x1="19" y1="5" x2="5" y2="19"></line><circle cx="6.5" cy="6.5" r="2.5"></circle><circle cx="17.5" cy="17.5" r="2.5"></circle></svg>;
const IconUserSingle = () => <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2"></path><circle cx="12" cy="7" r="4"></circle></svg>;
const IconRefresh = () => <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><polyline points="23 4 23 10 17 10"></polyline><polyline points="1 20 1 14 7 14"></polyline><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15"></path></svg>;
const IconCalendar = () => <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><rect x="3" y="4" width="18" height="18" rx="2" ry="2"></rect><line x1="16" y1="2" x2="16" y2="6"></line><line x1="8" y1="2" x2="8" y2="6"></line><line x1="3" y1="10" x2="21" y2="10"></line></svg>;
const IconFilter = () => <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3"></polygon></svg>;
const IconMegaphone = () => <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"></polygon><path d="M19.07 4.93a10 10 0 0 1 0 14.14M15.54 8.46a5 5 0 0 1 0 7.07"></path></svg>;
const IconShoppingBag = () => <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><path d="M6 2L3 6v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V6l-3-4z"></path><line x1="3" y1="6" x2="21" y2="6"></line><path d="M16 10a4 4 0 0 1-8 0"></path></svg>;
const IconWallet = () => <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><path d="M20 12V8H6a2 2 0 0 1-2-2c0-1.1.9-2 2-2h12v4"></path><path d="M4 6v12c0 1.1.9 2 2 2h14v-4"></path><path d="M18 12a2 2 0 0 0-2 2c0 1.1.9 2 2 2h4v-4h-4z"></path></svg>;
const IconDownload = () => <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" style={{ width: '16px', height: '16px' }}><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path><polyline points="7 10 12 15 17 10"></polyline><line x1="12" y1="15" x2="12" y2="3"></line></svg>;


import {
  ComposableMap,
  Geographies,
  Geography,
  Marker
} from "react-simple-maps";
import { useResponsiveDateRange } from "@/features/dashboard/use-responsive-date-range";

const geoUrl = "https://raw.githubusercontent.com/superpikar/indonesia-geojson/master/indonesia.geojson";
export default function DashboardPage() {
  const { authFetch, logout, user } = useAuth();
  const router = useRouter();
  const [mounted, setMounted] = useState(false);
  const [data, setData] = useState<any>(null);
  const [trendData, setTrendData] = useState<any[]>([]);
  const [cityData, setCityData] = useState<any[]>([]);
  const [aovData, setAovData] = useState<any>(null);
  const [aovRange, setAovRange] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<any>(null);
  const [kpiData, setKpiData] = useState<any>(null);
  const [showTrendModal, setShowTrendModal] = useState(false);
  const [selectedDate, setSelectedDate] = useState<any>(null);
  const [dateDetails, setDateDetails] = useState<any[]>([]);
  const [showDateModal, setShowDateModal] = useState(false);
  const [loadingDetails, setLoadingDetails] = useState(false);
  const [downloading, setDownloading] = useState(false);
  const [showUserDropdown, setShowUserDropdown] = useState(false);
  const [showEditProfileModal, setShowEditProfileModal] = useState(false);
  const [showChangePasswordModal, setShowChangePasswordModal] = useState(false);
  const [hoveredAovIndex, setHoveredAovIndex] = useState<any>(null);

  const [trendPage, setTrendPage] = useState(1);
  const [datePage, setDatePage] = useState(1);
  const itemsPerPage = 10;

  const handleDownload = async () => {
    const element = document.querySelector('.db-content');
    if (!element) return;
    setDownloading(true);
    try {
      const canvas = await html2canvas(element as HTMLElement, { scale: 2, useCORS: true });
      const image = canvas.toDataURL('image/png');
      const link = document.createElement('a');
      link.href = image;
      link.download = `dashboard-performa-${new Date().toISOString().slice(0, 10)}.png`;
      link.click();
    } catch (err: any) {
      console.error('Gagal mengunduh dashboard:', err);
    } finally {
      setDownloading(false);
    }
  };


  // City Modal States
  const [showCityModal, setShowCityModal] = useState(false);
  const [citySearchTerm, setCitySearchTerm] = useState('');
  const [cityCurrentPage, setCityCurrentPage] = useState(1);
  const [citySortConfig, setCitySortConfig] = useState({ key: 'revenue', direction: 'desc' });

  // Date Filter States
  const INSIGHT_RANGE_KEY = 'provio_insight_dashboard_range';
  const [dateRange, setDateRange] = useResponsiveDateRange(() => {
    if (typeof window === 'undefined') return 'LAST_30_DAYS';
    try {
      const saved = sessionStorage.getItem(INSIGHT_RANGE_KEY);
      if (!saved || saved === 'ALL') return 'LAST_30_DAYS';
      return saved;
    } catch {
      return 'LAST_30_DAYS';
    }
  });
  const { t } = useLocale();
  const [allKnownDates, setAllKnownDates] = useState<string[]>([]);
  const [refreshingRange, setRefreshingRange] = useState(false);
  const reqSeqRef = useRef(0);

  const currentMonthKey = useMemo(() => toLocalDateKey(new Date()).slice(0, 7), []);
  const activeBounds = useMemo(() => dateRangeBounds(dateRange), [dateRange]);
  const [customFrom, setCustomFrom] = useState('');
  const [customTo, setCustomTo] = useState('');

  useEffect(() => {
    setCustomFrom(activeBounds.from);
    setCustomTo(activeBounds.to);
  }, [activeBounds.from, activeBounds.to]);

  const availableMonths = useMemo(() => {
    const seed: string[] = [...allKnownDates];
    const now = new Date();
    for (let i = 0; i < 12; i++) {
      const d = new Date(now.getFullYear(), now.getMonth() - i, 1);
      seed.push(toLocalDateKey(d));
    }
    return monthsOf(seed);
  }, [allKnownDates]);

  const changeDateRange = (next: DateRangeValue) => {
    setDateRange(next);
    try {
      sessionStorage.setItem(INSIGHT_RANGE_KEY, next);
    } catch {
      /* ignore */
    }
  };

  useEffect(() => {
    setMounted(true);
    if (!authFetch) return;

    const seq = ++reqSeqRef.current;
    const { from, to } = dateRangeBounds(dateRange);
    const cacheKey = `provio_dashboard_cache:${dateRange}`;
    const qs = new URLSearchParams();
    if (from) qs.set('from', from);
    if (to) qs.set('to', to);
    const qSuffix = qs.toString() ? `?${qs.toString()}` : '';

    // Check sessionStorage cache for this specific dateRange
    const cachedData = sessionStorage.getItem(cacheKey);
    let hasCache = false;
    if (cachedData) {
      try {
        const parsed = JSON.parse(cachedData);
        setData(parsed.data);
        setTrendData(parsed.trendData);
        setCityData(parsed.cityData);
        setAovData(parsed.aovData);
        setAovRange(parsed.aovRange);
        if (parsed.kpiData) setKpiData(parsed.kpiData);
        setLoading(false);
        hasCache = true;
      } catch (e: any) {
        console.error('Failed to parse cached dashboard data:', e);
      }
    }

    if (data) {
      setRefreshingRange(true);
    }

    const fetchData = async () => {
      try {
        const [dashRes, trendRes, cityRes, aovRes, rangeRes, kpiRes] = await Promise.all([
          authFetch(`/api/v1/insight/salespro/dashboard${qSuffix}`),
          authFetch(`/api/v1/insight/salespro/daily-trend${qSuffix}`),
          authFetch(`/api/v1/insight/salespro/revenue-by-city${qSuffix}`),
          authFetch(`/api/v1/insight/salespro/aov-per-user${qSuffix}`),
          authFetch(`/api/v1/insight/salespro/aov-range${qSuffix}`),
          authFetch(`/api/v1/insight/dashboard/kpi-summary${qSuffix}`)
        ]);

        if (!dashRes.ok || !trendRes.ok || !cityRes.ok || !aovRes.ok || !rangeRes.ok) throw new Error('Failed to fetch data');

        const [dashJson, trendJson, cityJson, aovJson, rangeJson, kpiJson] = await Promise.all([
          dashRes.json(),
          trendRes.json(),
          cityRes.json(),
          aovRes.json(),
          rangeRes.json(),
          kpiRes.ok ? kpiRes.json() : null
        ]);

        if (seq !== reqSeqRef.current) return;

        setData(dashJson);
        const sortedTrend = [...(trendJson && trendJson.data ? trendJson.data : [])].sort((a, b) => a.tanggal.localeCompare(b.tanggal));
        setTrendData(sortedTrend);
        if (sortedTrend.length > 0) {
          setAllKnownDates((prev) =>
            Array.from(new Set([...prev, ...sortedTrend.map((x: any) => String(x.tanggal || ''))]))
          );
        }
        setCityData(Array.isArray(cityJson) ? cityJson : []);
        setAovData(aovJson);
        setAovRange(Array.isArray(rangeJson) ? rangeJson : []);
        if (kpiJson) setKpiData(kpiJson);
        setError(null);

        try {
          sessionStorage.setItem(cacheKey, JSON.stringify({
            data: dashJson,
            trendData: sortedTrend,
            cityData: Array.isArray(cityJson) ? cityJson : [],
            aovData: aovJson,
            aovRange: Array.isArray(rangeJson) ? rangeJson : [],
            kpiData: kpiJson
          }));
        } catch {
          console.warn("Storage quota exceeded, skipping cache save.");
        }
      } catch (err: any) {
        if (seq === reqSeqRef.current && !hasCache) setError(err.message);
      } finally {
        if (seq === reqSeqRef.current) {
          setLoading(false);
          setRefreshingRange(false);
        }
      }
    };
    fetchData();
  }, [authFetch, dateRange]);

  const handlePointClick = async (e: any, item: any) => {
    e.stopPropagation();
    setSelectedDate(item.tanggal);
    setShowDateModal(true);
    setLoadingDetails(true);
    setDatePage(1); // Reset page to 1
    try {
      const res = await authFetch(`/api/v1/insight/salespro/daily-details?date=${item.tanggal}&page=1&limit=100`);
      if (!res.ok) throw new Error('Failed to fetch details');
      const json = await res.json();
      setDateDetails(json.data || []);
    } catch (err: any) {
      console.error(err);
    } finally {
      setLoadingDetails(false);
    }
  };

  if (!mounted) return null;
  if (loading) {
    return (
      <div style={{ padding: '0px', fontFamily: 'Inter, system-ui, sans-serif' }}>
        {/* Style injection for Shimmer Animation */}
        <style dangerouslySetInnerHTML={{
          __html: `
          @keyframes shimmer {
            0% {
              background-position: -200% 0;
            }
            100% {
              background-position: 200% 0;
            }
          }
          .skeleton-shimmer {
            background: linear-gradient(90deg, #f1f5f9 25%, #e2e8f0 50%, #f1f5f9 75%);
            background-size: 200% 100%;
            animation: shimmer 1.5s infinite linear;
          }
          .pulse-soft {
            animation: pulse 2s infinite ease-in-out;
          }
          @keyframes pulse {
            0%, 100% { opacity: 0.6; }
            50% { opacity: 1; }
          }
        `}} />

        {/* Topbar Skeleton */}
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '28px', borderBottom: '1px solid #e2e8f0', paddingBottom: '16px' }}>
          <div>
            <div style={{ height: '24px', width: '200px', borderRadius: '6px', marginBottom: '8px' }} className="skeleton-shimmer" />
            <div style={{ height: '14px', width: '120px', borderRadius: '4px' }} className="skeleton-shimmer" />
          </div>
          <div style={{ display: 'flex', gap: '12px' }}>
            <div style={{ height: '36px', width: '150px', borderRadius: '8px' }} className="skeleton-shimmer" />
            <div style={{ height: '36px', width: '100px', borderRadius: '8px' }} className="skeleton-shimmer" />
          </div>
        </div>

        {/* KPI Grid Skeleton */}
        <div className="mb-6 grid grid-cols-2 gap-3 lg:grid-cols-5 lg:gap-4">
          {[1, 2, 3, 4, 5].map((i) => (
            <div key={i} style={{ background: 'white', borderRadius: '16px', padding: '20px', border: '1px solid #e5e7eb', boxShadow: '0 1px 3px rgba(0,0,0,0.05)' }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: '16px' }}>
                <div style={{ height: '14px', width: '80px', borderRadius: '4px' }} className="skeleton-shimmer" />
                <div style={{ height: '32px', width: '32px', borderRadius: '8px' }} className="skeleton-shimmer" />
              </div>
              <div style={{ height: '28px', width: '120px', borderRadius: '6px', marginBottom: '8px' }} className="skeleton-shimmer" />
              <div style={{ height: '12px', width: '60px', borderRadius: '4px' }} className="skeleton-shimmer" />
            </div>
          ))}
        </div>

        {/* Charts Grid Skeleton */}
        <div className="mb-6 grid grid-cols-1 gap-3 lg:grid-cols-[1.2fr_0.8fr_1fr] lg:gap-4">
          {/* Chart 1: Trend Chart */}
          <div style={{ background: 'white', borderRadius: '16px', padding: '20px', border: '1px solid #e5e7eb', minHeight: '300px' }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: '20px' }}>
              <div style={{ height: '18px', width: '150px', borderRadius: '4px' }} className="skeleton-shimmer" />
              <div style={{ height: '14px', width: '80px', borderRadius: '4px' }} className="skeleton-shimmer" />
            </div>
            <div style={{ display: 'flex', alignItems: 'flex-end', height: '180px', gap: '12px', paddingBottom: '10px' }}>
              {[1, 2, 3, 4, 5, 6, 7, 8, 9, 10].map((i) => (
                <div key={i} style={{ flex: 1, height: `${20 + (i * 12) % 120}px`, borderRadius: '4px 4px 0 0' }} className="skeleton-shimmer" />
              ))}
            </div>
          </div>

          {/* Chart 2: Donut Chart */}
          <div style={{ background: 'white', borderRadius: '16px', padding: '20px', border: '1px solid #e5e7eb', display: 'flex', flexDirection: 'column', justifyContent: 'space-between' }}>
            <div style={{ height: '18px', width: '100px', borderRadius: '4px', marginBottom: '16px' }} className="skeleton-shimmer" />
            <div style={{ display: 'flex', justifyContent: 'center', alignItems: 'center', height: '140px' }}>
              <div style={{ width: '120px', height: '120px', borderRadius: '50%', border: '12px solid #f1f5f9', display: 'flex', justifyContent: 'center', alignItems: 'center' }} className="pulse-soft">
                <div style={{ width: '60px', height: '60px', borderRadius: '50%', background: 'white', boxShadow: '0 2px 8px rgba(0,0,0,0.05)' }} />
              </div>
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: '8px', marginTop: '16px' }}>
              <div style={{ height: '12px', width: '80%', borderRadius: '4px' }} className="skeleton-shimmer" />
              <div style={{ height: '12px', width: '60%', borderRadius: '4px' }} className="skeleton-shimmer" />
            </div>
          </div>

          {/* Chart 3: Market Map */}
          <div style={{ background: 'white', borderRadius: '16px', padding: '20px', border: '1px solid #e5e7eb' }}>
            <div style={{ height: '18px', width: '120px', borderRadius: '4px', marginBottom: '16px' }} className="skeleton-shimmer" />
            <div style={{ height: '140px', borderRadius: '12px', marginBottom: '16px' }} className="skeleton-shimmer" />
            <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
              <div style={{ height: '14px', width: '90%', borderRadius: '4px' }} className="skeleton-shimmer" />
              <div style={{ height: '14px', width: '80%', borderRadius: '4px' }} className="skeleton-shimmer" />
            </div>
          </div>
        </div>

        {/* Table Skeleton */}
        <div style={{ background: 'white', borderRadius: '16px', padding: '20px', border: '1px solid #e5e7eb' }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: '20px' }}>
            <div style={{ height: '18px', width: '200px', borderRadius: '4px' }} className="skeleton-shimmer" />
            <div style={{ height: '14px', width: '80px', borderRadius: '4px' }} className="skeleton-shimmer" />
          </div>
          <div style={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>
            {[1, 2, 3, 4, 5].map((i) => (
              <div key={i} style={{ display: 'flex', gap: '16px', alignItems: 'center' }}>
                <div style={{ height: '24px', width: '24px', borderRadius: '6px' }} className="skeleton-shimmer" />
                <div style={{ flex: 2, height: '16px', borderRadius: '4px' }} className="skeleton-shimmer" />
                <div style={{ flex: 1, height: '16px', borderRadius: '4px' }} className="skeleton-shimmer" />
                <div style={{ flex: 1, height: '16px', borderRadius: '4px' }} className="skeleton-shimmer" />
              </div>
            ))}
          </div>
        </div>
      </div>
    );
  }
  if (error) return <div style={{ padding: '40px', textAlign: 'center', color: 'red' }}>Error: {error}</div>;

  const totalRevenue = data.range_harga?.reduce((acc: any, curr: any) => acc + curr.revenue, 0) || 0;
  const totalQty = data.moving_sales_induk?.reduce((acc: any, curr: any) => acc + curr.total_qty, 0) || 0;
  const avgOrderValue = totalRevenue / (data.performa_induk?.reduce((acc: any, curr: any) => acc + curr.total_order, 0) || 1);

  // Dynamic variables for Strategic Performance Insights
  const topProduct = data && data.variasi_terlaris?.length > 0 ? data.variasi_terlaris[0] : null;
  const topCity = cityData && cityData.length > 0 ? [...cityData].sort((a, b) => b.revenue - a.revenue)[0] : null;
  const displayAov = kpiData ? Math.round(kpiData.avg_order_value) : Math.round(avgOrderValue);

  const cityCoordinates = {
    // DKI Jakarta & Jabodetabek
    "KOTA ADM. JAKARTA SELATAN": [106.82, -6.28],
    "KOTA ADM. JAKARTA BARAT": [106.75, -6.17],
    "KOTA ADM. JAKARTA UTARA": [106.89, -6.12],
    "KOTA ADM. JAKARTA TIMUR": [106.90, -6.23],
    "KOTA ADM. JAKARTA PUSAT": [106.84, -6.18],
    "KOTA BEKASI": [106.98, -6.23],
    "KAB. BEKASI": [107.15, -6.25],
    "KOTA TANGERANG": [106.63, -6.17],
    "KAB. TANGERANG": [106.45, -6.20],
    "KOTA TANGERANG SELATAN": [106.70, -6.28],
    "KOTA DEPOK": [106.82, -6.40],
    "KOTA BOGOR": [106.79, -6.59],
    "KAB. BOGOR": [106.75, -6.50],
    "KOTA SERANG": [106.15, -6.12],

    // Jawa Barat
    "KOTA BANDUNG": [107.61, -6.91],
    "KAB. BANDUNG": [107.50, -7.02],
    "KOTA CIMAHI": [107.54, -6.87],
    "KOTA CIREBON": [108.55, -6.72],
    "KOTA TASIKMALAYA": [108.21, -7.32],
    "KOTA SUKABUMI": [106.92, -6.92],
    "KAB. KARAWANG": [107.30, -6.30],

    // Jawa Tengah & DIY
    "KOTA SEMARANG": [110.42, -6.99],
    "KOTA SURAKARTA": [110.82, -7.56],
    "KOTA YOGYAKARTA": [110.37, -7.79],
    "KAB. SLEMAN": [110.35, -7.70],
    "KOTA SALATIGA": [110.50, -7.33],
    "KOTA PEKALONGAN": [109.67, -6.88],

    // Jawa Timur
    "KOTA SURABAYA": [112.75, -7.25],
    "KOTA MALANG": [112.63, -7.98],
    "KOTA KEDIRI": [112.01, -7.81],
    "KOTA MADIUN": [111.52, -7.62],
    "KOTA BLITAR": [112.16, -8.10],
    "KOTA PROBOLINGGO": [113.21, -7.75],
    "KOTA PASURUAN": [112.90, -7.64],

    // Sumatera
    "KOTA MEDAN": [98.67, 3.59],
    "KOTA PALEMBANG": [104.75, -2.97],
    "KOTA PEKANBARU": [101.44, 0.50],
    "KOTA BATAM": [104.03, 1.04],
    "KOTA PADANG": [100.37, -0.94],
    "KOTA BANDAR LAMPUNG": [105.25, -5.42],
    "KOTA JAMBI": [103.61, -1.60],
    "KOTA BENGKULU": [102.26, -3.79],
    "KOTA BANDA ACEH": [95.32, 5.55],
    "KOTA LHOKSEUMAWE": [97.14, 5.17],

    // Bali & Nusa Tenggara
    "KOTA DENPASAR": [115.21, -8.65],
    "KAB. BADUNG": [115.18, -8.50],
    "KOTA MATARAM": [116.11, -8.58],
    "KOTA KUPANG": [123.58, -10.16],

    // Kalimantan
    "KOTA BANJARMASIN": [114.59, -3.31],
    "KOTA BALIKPAPAN": [116.89, -1.24],
    "KOTA PONTIANAK": [109.32, -0.02],
    "KOTA SAMARINDA": [117.15, -0.49],
    "KOTA PALANGKARAYA": [113.92, -2.21],
    "KOTA TARAKAN": [117.61, 3.32],

    // Sulawesi & Maluku & Papua
    "KOTA MAKASSAR": [119.43, -5.14],
    "KOTA MANADO": [124.84, 1.48],
    "KOTA PALU": [119.86, -0.89],
    "KOTA KENDARI": [122.51, -3.99],
    "KOTA GORONTALO": [123.06, 0.54],
    "KOTA AMBON": [128.18, -3.69],
    "KOTA TERNATE": [127.38, 0.84],
    "KOTA JAYAPURA": [140.71, -2.59],
    "KOTA SORONG": [131.25, -0.88]
  };

  const formatIDR = (val: any) => new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(val);
  const formatCompactIDR = (val: number) => {
    if (!val) return 'Rp 0';
    if (val >= 1_000_000_000) return `Rp ${(val / 1_000_000_000).toFixed(2)} M`;
    if (val >= 1_000_000) return `Rp ${(val / 1_000_000).toFixed(1)} jt`;
    return formatIDR(val);
  };
  const periodCaption = dateRangeLabel(dateRange);
  const todayKey = toLocalDateKey(new Date());

  return (
    <>
      {/* Topbar */}
      <Topbar title="Dashboard Performa" subtitle="Ringkasan performa penjualan produk">
        <DateRangeSelect
          value={dateRange}
          onChange={changeDateRange}
          months={availableMonths}
          align="end"
          hideAllOption
        />
      </Topbar>

      <div className="db-content">
        {/* Interactive Date Filter Bar */}
        <div
          className="pv-date-bar"
          style={{
            display: 'flex',
            flexWrap: 'wrap',
            alignItems: 'center',
            justifyContent: 'space-between',
            gap: '10px',
            background: '#ffffff',
            border: '1px solid #e2e8f0',
            borderRadius: '14px',
            padding: '10px 14px',
            marginBottom: '18px',
            boxShadow: '0 1px 2px rgba(15, 23, 42, 0.04)',
          }}
        >
          <div className="pv-date-presets" style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: '6px' }}>
            {[
              { code: 'TODAY', label: t('Hari Ini', 'Today') },
              { code: 'YESTERDAY', label: t('Kemarin', 'Yesterday') },
              { code: 'LAST_7_DAYS', label: t('7 Hari', '7 Days') },
              { code: 'LAST_30_DAYS', label: t('30 Hari', '30 Days') },
              { code: `MONTH:${currentMonthKey}`, label: t('Bulan Ini', 'This Month') },
            ].map((preset) => {
              const active = dateRange === preset.code;
              return (
                <button
                  key={preset.code}
                  type="button"
                  onClick={() => changeDateRange(preset.code)}
                  style={{
                    height: '32px',
                    padding: '0 12px',
                    borderRadius: '9px',
                    border: active ? '1px solid #007AFF' : '1px solid #e2e8f0',
                    background: active ? '#007AFF' : '#f8fafc',
                    color: active ? '#ffffff' : '#334155',
                    fontSize: '12px',
                    fontWeight: 600,
                    cursor: 'pointer',
                    transition: 'all 0.15s',
                  }}
                >
                  {preset.label}
                </button>
              );
            })}
          </div>

          <div className="pv-date-custom" style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: '8px' }}>
            <label style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontSize: '12px', fontWeight: 600, color: '#475569' }}>
              <span>{t('Dari', 'From')}</span>
              <input
                type="date"
                value={customFrom}
                max={customTo || todayKey}
                onChange={(e) => {
                  const f = e.target.value;
                  setCustomFrom(f);
                  const t = customTo || f;
                  if (f && t && f <= t) changeDateRange(`CUSTOM:${f}:${t}`);
                }}
                style={{
                  height: '32px',
                  padding: '0 10px',
                  borderRadius: '9px',
                  border: '1px solid #cbd5e1',
                  fontSize: '12px',
                  color: '#0f172a',
                  background: '#ffffff',
                }}
              />
            </label>
            <label style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontSize: '12px', fontWeight: 600, color: '#475569' }}>
              <span>{t('Sampai', 'To')}</span>
              <input
                type="date"
                value={customTo}
                min={customFrom || undefined}
                max={todayKey}
                onChange={(e) => {
                  const t = e.target.value;
                  setCustomTo(t);
                  const f = customFrom || t;
                  if (f && t && f <= t) changeDateRange(`CUSTOM:${f}:${t}`);
                }}
                style={{
                  height: '32px',
                  padding: '0 10px',
                  borderRadius: '9px',
                  border: '1px solid #cbd5e1',
                  fontSize: '12px',
                  color: '#0f172a',
                  background: '#ffffff',
                }}
              />
            </label>
            {dateRange !== 'LAST_30_DAYS' && (
              <button
                type="button"
                onClick={() => changeDateRange('LAST_30_DAYS')}
                style={{
                  height: '32px',
                  padding: '0 10px',
                  borderRadius: '9px',
                  border: '1px solid #bfdbfe',
                  background: '#eff6ff',
                  color: '#007AFF',
                  fontSize: '12px',
                  fontWeight: 600,
                  cursor: 'pointer',
                }}
              >
                Reset
              </button>
            )}
            {refreshingRange && (
              <span style={{ fontSize: '11.5px', fontWeight: 600, color: '#007AFF' }}>{t('Memperbarui…', 'Updating…')}</span>
            )}
          </div>
        </div>

        {/* KPI Cards */}
        <div className="kpi-grid">
          {/* Card 1 */}
          <div className="kpi-card">
            <div className="kpi-card-header">
              <span className="kpi-card-label">{t('Total Penjualan', 'Total Sales')}</span>
              <div className="kpi-card-icon" style={{ background: '#eff6ff', color: '#3b82f6' }}>
                <IconDollar />
              </div>
            </div>
            <div className="kpi-card-value">
              {formatCompactIDR(kpiData ? Number(kpiData.revenue || 0) : totalRevenue)}
            </div>
            <div className="kpi-card-change up">
              ▲ Revenue
            </div>
            <div className="kpi-card-period">{periodCaption}</div>
          </div>

          {/* Card 2 */}
          <div className="kpi-card">
            <div className="kpi-card-header">
              <span className="kpi-card-label">Total Unit Terjual</span>
              <div className="kpi-card-icon" style={{ background: '#ecfdf5', color: '#10b981' }}>
                <IconShoppingBag />
              </div>
            </div>
            <div className="kpi-card-value">
              {kpiData ? Number(kpiData.total_units_sold || 0).toLocaleString('id-ID') : totalQty.toLocaleString('id-ID')}
            </div>
            <div className="kpi-card-change up">
              ▲ SKU
            </div>
            <div className="kpi-card-period">Unit dari seluruh SKU</div>
          </div>

          {/* Card 3 */}
          <div className="kpi-card">
            <div className="kpi-card-header">
              <span className="kpi-card-label">Avg. Order Value</span>
              <div className="kpi-card-icon" style={{ background: '#f3e8ff', color: '#a855f7' }}>
                <IconWallet />
              </div>
            </div>
            <div className="kpi-card-value">
              Rp {kpiData ? Math.round(kpiData.avg_order_value).toLocaleString('id-ID') : Math.round(avgOrderValue).toLocaleString('id-ID')}
            </div>
            <div className="kpi-card-change up">
              ▲ AOV
            </div>
            <div className="kpi-card-period">Transaksi pesanan rata-rata</div>
          </div>

          {/* Card 4 */}
          <div className="kpi-card">
            <div className="kpi-card-header">
              <span className="kpi-card-label">Total Spend Iklan</span>
              <div className="kpi-card-icon" style={{ background: '#fff7ed', color: '#f97316' }}>
                <IconMegaphone />
              </div>
            </div>
            <div className="kpi-card-value">
              {kpiData
                ? new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(kpiData.total_spend_ads)
                : (data.total_iklan ? new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(data.total_iklan) : 'Rp 0')}
            </div>
            <div className="kpi-card-change up">
              ▲ Ads
            </div>
            <div className="kpi-card-period">Total biaya iklan</div>
          </div>

          {/* Card 5 */}
          <div className="kpi-card">
            <div className="kpi-card-header">
              <span className="kpi-card-label">Total Pesanan</span>
              <div className="kpi-card-icon" style={{ background: '#f0fdf4', color: '#22c55e' }}>
                <IconCart />
              </div>
            </div>
            <div className="kpi-card-value">
              {Number(kpiData?.total_orders || 0).toLocaleString('id-ID')}
            </div>
            <div className="kpi-card-change up">
              ▲ Order
            </div>
            <div className="kpi-card-period">Total pesanan</div>
          </div>
        </div>

        {/* Charts Row */}
        <div className="charts-grid">
          {/* Trend Chart (Dynamic) */}
          <div
            className="chart-card"
            onClick={() => { setShowTrendModal(true); setTrendPage(1); }}
            style={{ cursor: 'pointer' }}
          >
            <div className="chart-card-header">
              <div className="chart-card-title">
                Tren Penjualan Harian (Revenue)
                <span style={{ fontSize: '10px', color: '#3b82f6', marginLeft: '8px', fontWeight: 'normal' }}>[Klik untuk Detail]</span>
              </div>
            </div>
            <div className="trend-legend">
              <div className="trend-legend-item">
                <div className="trend-legend-dot" style={{ background: '#3b82f6' }}></div>
                Revenue (Rp)
              </div>
            </div>
            {/* Dynamic Chart Area */}
            <div className="trend-chart-area" style={{ marginTop: '20px' }}>
              <div style={{ position: 'absolute', top: 0, bottom: 0, left: 0, width: '60px', display: 'flex', flexDirection: 'column', justifyContent: 'space-between', fontSize: '10px', color: '#94a3b8' }}>
                {(() => {
                  const maxRev = Math.max(...(trendData?.map(d => d.revenue) || [1000000]));
                  return [maxRev, maxRev * 0.75, maxRev * 0.5, maxRev * 0.25, 0].map((v, i) => (
                    <span key={i}>Rp {(v / 1000000).toFixed(1)}jt</span>
                  ));
                })()}
              </div>

              <div style={{ position: 'absolute', left: '65px', right: '10px', top: '10px', bottom: '20px' }}>
                {/* Grid lines */}
                {[0, 1, 2, 3, 4].map(i => (
                  <div key={i} style={{ position: 'absolute', width: '100%', height: '1px', background: '#f1f5f9', top: `${(i / 4) * 100}%` }}></div>
                ))}
                <svg viewBox="0 0 100 100" preserveAspectRatio="none" style={{ width: '100%', height: '100%', overflow: 'visible', position: 'absolute', bottom: 0 }}>
                  <defs>
                    <linearGradient id="mainTrendGradient" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stopColor="#3b82f6" stopOpacity="0.2" />
                      <stop offset="100%" stopColor="#3b82f6" stopOpacity="0" />
                    </linearGradient>
                  </defs>
                  {(() => {
                    const trend = trendData || [];
                    if (trend.length === 0) return null;
                    const maxRev = Math.max(...trend.map(d => d.revenue)) || 1;

                    if (trend.length === 1) {
                      const d = trend[0];
                      const y = 100 - (d.revenue / maxRev) * 100;
                      return (
                        <g onClick={(e) => handlePointClick(e, d)} style={{ cursor: 'pointer' }}>
                          <line x1="50" y1={y} x2="50" y2="100" stroke="#3b82f6" strokeWidth="1" strokeDasharray="2,2" />
                          <circle cx="50" cy={y} r="3" fill="#3b82f6" />
                        </g>
                      );
                    }

                    const points = trend.map((d, i) => {
                      const x = (i / (trend.length - 1)) * 100;
                      const y = 100 - (d.revenue / maxRev) * 100;
                      return `${x},${y}`;
                    }).join(' L ');

                    const areaPoints = `0,100 L ${points} L 100,100 Z`;

                    return (
                      <>
                        <path d={areaPoints} fill="url(#mainTrendGradient)" className="animated-area" />
                        <path d={`M ${points}`} fill="none" stroke="#3b82f6" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" vectorEffect="non-scaling-stroke" className="animated-path" />
                        {trend.map((d, i) => {
                          const x = (i / (trend.length - 1)) * 100;
                          const y = 100 - (d.revenue / maxRev) * 100;
                          const formattedDate = d.tanggal.split('-').reverse().join('/');
                          const formattedRev = new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(d.revenue);

                          return (
                            <g key={i} className="chart-point-group" onClick={(e) => handlePointClick(e, d)} style={{ cursor: 'pointer' }}>
                              {/* Vertical Hover Line */}
                              <line
                                x1={x} y1="0" x2={x} y2="100"
                                stroke="#3b82f6" strokeWidth="0.5" strokeDasharray="2,2"
                                className="chart-hover-line"
                                vectorEffect="non-scaling-stroke"
                              />
                              <circle
                                cx={x} cy={y} r="1.5"
                                fill="white" stroke="#3b82f6" strokeWidth="1"
                                vectorEffect="non-scaling-stroke"
                                style={{ zIndex: 10, position: 'relative' }}
                              />
                              <foreignObject x={x - 35} y={y - 35} width="70" height="32" className="chart-tooltip" style={{ overflow: 'visible', zIndex: 9999 }}>
                                <div style={{
                                  background: '#000000',
                                  color: '#ffffff',
                                  padding: '3px 6px',
                                  borderRadius: '6px',
                                  boxShadow: '0 4px 6px -1px rgba(0, 0, 0, 0.5)',
                                  border: '1px solid #334155',
                                  display: 'flex',
                                  flexDirection: 'column',
                                  gap: '0px',
                                  pointerEvents: 'none',
                                  textAlign: 'center',
                                  width: '100%',
                                  opacity: 1
                                }}>
                                  <div style={{ fontSize: '7px', color: '#94a3b8', lineHeight: 1 }}>{formattedDate}</div>
                                  <div style={{ fontSize: '9px', fontWeight: '800', color: '#3b82f6', lineHeight: 1.2 }}>{formattedRev}</div>
                                </div>
                              </foreignObject>
                            </g>
                          );
                        })}
                      </>
                    );
                  })()}
                </svg>
              </div>

              <div style={{ position: 'absolute', bottom: '-20px', left: '65px', right: '10px', display: 'flex', justifyContent: 'space-between', fontSize: '9px', color: '#94a3b8' }}>
                {trendData?.filter((_, i, arr) => i % Math.ceil(arr.length / 6) === 0).map((d, i) => (
                  <span key={i}>{d.tanggal.split('-').slice(1).join('/')}</span>
                ))}
              </div>
            </div>
          </div>

          {/* AOV per User Card */}
          <div className="chart-card">
            <div className="chart-card-header">
              <div className="chart-card-title">AOV per User (Rata-rata) <span className="info-icon">i</span></div>
            </div>

            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', marginBottom: '24px' }}>
              <div>
                <div className="ltv-subtitle">Rata-rata belanja per user unik</div>
                <div className="ltv-value">{formatIDR(kpiData?.aov_per_user || 0)}</div>
                <div className="ltv-change">▲ Akumulasi <span style={{ color: '#94a3b8', fontWeight: 'normal', fontSize: '11px' }}>Seluruh Data</span></div>
              </div>
              <div className="kpi-card-icon" style={{ background: '#eff6ff', color: '#3b82f6' }}>
                <IconUserSingle />
              </div>
            </div>

            <div className="donut-container" style={{ marginTop: '0' }}>
              <div className="donut-chart" style={{ width: '140px', height: '140px' }}>
                <svg viewBox="0 0 100 100" className="animated-donut" style={{ width: '100%', height: '100%', transform: 'rotate(-90deg)' }}>
                  {(() => {
                    const totalUsers = aovRange.reduce((acc, curr) => acc + curr.user_count, 0) || 1;
                    let currentOffset = 0;
                    const colors = ['#a855f7', '#3b82f6', '#10b981', '#f97316', '#ef4444'];

                    return aovRange.map((range, i) => {
                      const percent = (range.user_count / totalUsers) * 100;
                      const dashArray = `${percent} 100`;
                      const dashOffset = -currentOffset;
                      currentOffset += percent;

                      const isHovered = hoveredAovIndex === i;
                      const isAnyHovered = hoveredAovIndex !== null;

                      return (
                        <React.Fragment key={i}>
                          <circle
                            cx="50" cy="50" r="40"
                            fill="transparent"
                            stroke={colors[i % colors.length]}
                            strokeWidth={isHovered ? 23 : 18}
                            strokeDasharray={dashArray}
                            strokeDashoffset={dashOffset}
                            pathLength="100"
                            style={{
                              transition: 'stroke-width 0.25s cubic-bezier(0.4, 0, 0.2, 1), opacity 0.25s ease, filter 0.25s ease',
                              cursor: 'pointer',
                              opacity: isAnyHovered && !isHovered ? 0.45 : 1,
                              filter: isHovered ? 'drop-shadow(0 2px 5px rgba(0,0,0,0.15))' : 'none'
                            }}
                            onMouseEnter={() => setHoveredAovIndex(i)}
                            onMouseLeave={() => setHoveredAovIndex(null)}
                          />
                          {/* Small Gap */}
                          <circle
                            cx="50" cy="50" r="40"
                            fill="transparent"
                            stroke="white"
                            strokeWidth={isHovered ? 24 : 19}
                            strokeDasharray="0.5 100"
                            strokeDashoffset={-(currentOffset - 0.5)}
                            pathLength="100"
                            style={{
                              transition: 'stroke-width 0.25s cubic-bezier(0.4, 0, 0.2, 1), opacity 0.25s ease',
                              opacity: isAnyHovered && !isHovered ? 0.45 : 1,
                              pointerEvents: 'none'
                            }}
                          />
                        </React.Fragment>
                      );
                    });
                  })()}
                </svg>
                <div className="donut-center-text" style={{ transition: 'all 0.2s', display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', textAlign: 'center' }}>
                  {hoveredAovIndex !== null ? (
                    <>
                      <div className="total-label" style={{ fontSize: '8px', fontWeight: '800', color: ['#a855f7', '#3b82f6', '#10b981', '#f97316', '#ef4444'][hoveredAovIndex % 5], textTransform: 'uppercase', letterSpacing: '0.3px', marginBottom: '2px', maxWidth: '65px', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                        {aovRange[hoveredAovIndex].range}
                      </div>
                      <div className="total-value" style={{ fontSize: '13px', fontWeight: '800', color: '#0f172a', lineHeight: 1.1 }}>
                        {aovRange[hoveredAovIndex].user_count.toLocaleString('id-ID')}
                      </div>
                      <div style={{ fontSize: '8px', color: '#64748b', fontWeight: '600', marginTop: '1px' }}>
                        {((aovRange[hoveredAovIndex].user_count / (aovRange.reduce((acc, curr) => acc + curr.user_count, 0) || 1)) * 100).toFixed(1)}%
                      </div>
                    </>
                  ) : (
                    <>
                      <div className="total-label" style={{ fontSize: '9px', color: '#64748b' }}>Total User</div>
                      <div className="total-value" style={{ fontSize: '14px', fontWeight: '800', color: '#0f172a' }}>{aovData?.total_users?.toLocaleString('id-ID')}</div>
                    </>
                  )}
                </div>
              </div>

              <div className="donut-legend" style={{ gap: '6px' }}>
                {aovRange.map((range, i) => {
                  const colors = ['#a855f7', '#3b82f6', '#10b981', '#f97316', '#ef4444'];
                  const isHovered = hoveredAovIndex === i;
                  return (
                    <div
                      className="donut-legend-item"
                      key={i}
                      style={{
                        marginBottom: '2px',
                        background: isHovered ? '#f1f5f9' : 'transparent',
                        borderRadius: '6px',
                        padding: '4px 6px',
                        display: 'flex',
                        alignItems: 'center',
                        transition: 'all 0.25s cubic-bezier(0.4, 0, 0.2, 1)',
                        cursor: 'pointer',
                        transform: isHovered ? 'translateX(4px)' : 'none',
                        opacity: hoveredAovIndex !== null && !isHovered ? 0.6 : 1
                      }}
                      onMouseEnter={() => setHoveredAovIndex(i)}
                      onMouseLeave={() => setHoveredAovIndex(null)}
                    >
                      <div className="donut-legend-dot" style={{ background: colors[i % colors.length], width: isHovered ? '10px' : '8px', height: isHovered ? '10px' : '8px', transition: 'all 0.2s' }}></div>
                      <span className="donut-legend-label" style={{ fontSize: '10px', width: '80px', fontWeight: isHovered ? '700' : '500', color: isHovered ? '#0f172a' : '#64748b', marginLeft: '6px' }}>{range.range}</span>
                      <span className="donut-legend-value" style={{ fontSize: '10px', fontWeight: isHovered ? '800' : '600', color: isHovered ? '#0f172a' : '#334155' }}>{range.user_count.toLocaleString('id-ID')} User</span>
                    </div>
                  );
                })}
              </div>
            </div>

            <div style={{ marginTop: '20px', padding: '12px', background: '#eff6ff', borderRadius: '10px', display: 'flex', alignItems: 'center', gap: '10px' }}>
              <div style={{ fontSize: '18px' }}>💡</div>
              <div style={{ fontSize: '11px', color: '#1e40af', lineHeight: '1.4' }}>
                Meningkatkan **AOV** lebih efektif daripada sekadar menambah jumlah user untuk menaikkan profit.
              </div>
            </div>
          </div>

          {/* MarketMap */}
          <div className="chart-card">
            <div className="chart-card-header">
              <div className="chart-card-title">MarketMap <span className="info-icon">i</span></div>
            </div>

            <div style={{ display: 'flex', flexDirection: 'column', gap: '20px' }}>
              <div style={{ width: '100%' }}>
                {/* Static Map Image */}
                <div className="market-map-visual" style={{ background: 'transparent' }}>
                  <img
                    src="/insight/indonesia-map.png"
                    alt="Peta Indonesia"
                    style={{ width: '100%', height: 'auto', objectFit: 'contain', maxHeight: '300px' }}
                  />
                </div>
              </div>

              <div style={{ width: '100%' }}>
                <div className="market-top-list">
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '10px' }}>
                    <h4 style={{ margin: 0 }}>Revenue per Kota</h4>
                    <span
                      onClick={() => setShowCityModal(true)}
                      style={{ fontSize: '10px', color: '#3b82f6', cursor: 'pointer', fontWeight: '700' }}
                    >
                      [Detail]
                    </span>
                  </div>
                  {[...(Array.isArray(cityData) ? cityData : [])].sort((a, b) => b.revenue - a.revenue).slice(0, 5).map((city, i) => (
                    <div className="market-item" key={i}>
                      <span className="market-item-rank">{i + 1}.</span>
                      <span className="market-item-name" style={{ fontSize: '11px' }}>{city.city}</span>
                      <span className="market-item-value">{formatIDR(city.revenue)}</span>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          </div>
        </div>

        {/* SKU Table */}
        <div className="sku-section">
          <div className="sku-header">
            <div className="chart-card-title">Top SKU Rank (Real Data) <span className="info-icon">i</span></div>
          </div>

          <table className="stack-table sku-table">
            <thead>
              <tr>
                <th style={{ width: '50px' }}>Rank</th>
                <th>Nama Produk / Variasi</th>
                <th style={{ textAlign: 'right' }}>Unit Terjual</th>
                <th style={{ textAlign: 'right' }}>Penjualan (Rp)</th>
                <th style={{ textAlign: 'right' }}>Kontribusi Rev.</th>
              </tr>
            </thead>
            <tbody>
              {data.variasi_terlaris?.slice(0, 5).map((item: any, i: any) => (
                <tr key={i}>
                  <td><div className={`sku-rank-badge ${i === 0 ? 'gold' : i === 1 ? 'silver' : i === 2 ? 'bronze' : 'normal'}`}>{i + 1}</div></td>
                  <td>
                    <div className="sku-name">{item.nama_produk}</div>
                    <div style={{ fontSize: '11px', color: '#64748b' }}>{item.nama_variasi}</div>
                  </td>
                  <td style={{ textAlign: 'right' }}>{item.total_terjual.toLocaleString('id-ID')}</td>
                  <td style={{ textAlign: 'right', fontWeight: '600' }}>Rp {item.revenue.toLocaleString('id-ID')}</td>
                  <td style={{ textAlign: 'right' }}>{item.persentase_revenue_pct}%</td>
                </tr>
              ))}
            </tbody>
          </table>

          <div className="insight-bar">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"></path><line x1="12" y1="9" x2="12" y2="13"></line><line x1="12" y1="17" x2="12.01" y2="17"></line></svg>
            {data.variasi_terlaris && data.variasi_terlaris.length > 0 ? (
              <span>Produk terlaris: <strong>{data.variasi_terlaris[0].nama_produk} {data.variasi_terlaris[0].nama_variasi ? `(${data.variasi_terlaris[0].nama_variasi})` : ''}</strong> dengan <strong>{data.variasi_terlaris[0].total_terjual.toLocaleString('id-ID')} unit</strong> terjual dan kontribusi <strong>{data.variasi_terlaris[0].persentase_revenue_pct}%</strong> dari total penjualan.</span>
            ) : (
              <span>Belum ada data produk terlaris.</span>
            )}
          </div>
        </div>

        <div className="premium-card" style={{ padding: '40px', marginTop: '24px' }}>
          <div style={{ marginBottom: '32px' }}>
            <h3 className="section-title">Dashboard Performa™ Strategic Performance Insights</h3>
            <p className="section-desc">Rekomendasi optimasi akselerasi penjualan, efisiensi keranjang belanja (AOV), dan ekspansi wilayah pasar berbasis data.</p>
          </div>
          <div style={{ display: 'flex', flexDirection: 'column', gap: '24px' }}>
            {/* Insight 1: Volume & Revenue Champion */}
            <div className="insight-item-min">
              <span style={{ color: '#f59e0b', fontWeight: '800', fontSize: '12px' }}>01</span>
              <p style={{ fontSize: '14px', color: '#475569', lineHeight: '1.6' }}>
                <strong>Juara Penjualan Produk:</strong> {topProduct ? (
                  <>Produk <strong style={{ color: '#0f172a' }}>{topProduct.nama_produk} {topProduct.nama_variasi ? `(${topProduct.nama_variasi})` : ''}</strong> menjadi kontributor penjualan tertinggi dengan total <strong style={{ color: '#f59e0b' }}>{topProduct.total_terjual.toLocaleString('id-ID')} unit</strong> terjual, menyumbang <strong style={{ color: '#10b981' }}>{topProduct.persentase_revenue_pct}%</strong> terhadap total revenue bisnis.</>
                ) : (
                  <>Produk terlaris Anda memberikan kontribusi yang solid bagi perputaran modal bisnis Anda.</>
                )}
              </p>
            </div>

            {/* Insight 2: AOV Optimization */}
            <div className="insight-item-min">
              <span style={{ color: '#a855f7', fontWeight: '800', fontSize: '12px' }}>02</span>
              <p style={{ fontSize: '14px', color: '#475569', lineHeight: '1.6' }}>
                <strong>Efisiensi Keranjang Belanja (AOV):</strong> Rata-rata nilai transaksi Anda berada di angka <strong style={{ color: '#a855f7' }}>Rp {displayAov.toLocaleString('id-ID')}</strong>. Luncurkan program bundling menarik atau promo gratis ongkir minimum belanja guna meningkatkan nilai AOV per pembeli.
              </p>
            </div>

            {/* Insight 3: Market Penetration */}
            <div className="insight-item-min">
              <span style={{ color: '#3b82f6', fontWeight: '800', fontSize: '12px' }}>03</span>
              <p style={{ fontSize: '14px', color: '#475569', lineHeight: '1.6' }}>
                <strong>Penetrasi Wilayah Pasar:</strong> {topCity ? (
                  <>Wilayah <strong style={{ color: '#0f172a' }}>{topCity.city}</strong> mencatatkan kontribusi pasar tertinggi senilai <strong style={{ color: '#3b82f6' }}>Rp {topCity.revenue.toLocaleString('id-ID')}</strong>. Optimalkan kampanye iklan terarah dengan memprioritaskan geolokasi ini guna mendongkrak Return on Ad Spend (ROAS).</>
                ) : (
                  <>Rute sebaran kontribusi geografis berjalan seimbang di seluruh wilayah target pemasaran.</>
                )}
              </p>
            </div>
          </div>
        </div>

        <style jsx>{`
          .premium-card { background: white; border-radius: 16px; border: 1px solid #f1f5f9; transition: all 0.2s; position: relative; }
          .premium-card:hover { border-color: #cbd5e1; box-shadow: 0 4px 6px -1px rgba(0,0,0,0.05); }
          .section-title { font-size: 18px; font-weight: 800; color: #1e293b; margin: 0; }
          .section-desc { font-size: 13px; color: #64748b; margin: 4px 0 0 0; line-height: 1.5; }
          .insight-item-min { display: flex; gap: 16px; align-items: flex-start; }
        `}</style>
      </div>

      {/* Daily Trend Detail Modal */}
      {showTrendModal && (
        <div style={{
          position: 'fixed',
          top: 0, left: 0, right: 0, bottom: 0,
          background: 'rgba(15,23,42,0.6)',
          backdropFilter: 'blur(4px)',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          zIndex: 10000,
          padding: '20px'
        }} onClick={() => setShowTrendModal(false)}>
          <div style={{
            background: 'white',
            width: '100%',
            maxHeight: '80vh',
            maxWidth: '600px',
            borderRadius: '24px',
            boxShadow: '0 25px 50px -12px rgba(0,0,0,0.25)',
            display: 'flex',
            flexDirection: 'column',
            overflow: 'hidden'
          }} onClick={(e) => e.stopPropagation()}>
            <div style={{ padding: '24px', borderBottom: '1px solid #f1f5f9', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <div>
                <h2 style={{ fontSize: '18px', fontWeight: '800', color: '#0f172a' }}>Detail Penjualan Harian</h2>
                <p style={{ fontSize: '13px', color: '#64748b', marginTop: '2px' }}>Daftar pendapatan dan unit terjual per hari.</p>
              </div>
              <button
                onClick={() => setShowTrendModal(false)}
                style={{ padding: '8px', borderRadius: '8px', border: 'none', background: '#f1f5f9', cursor: 'pointer' }}
              >
                ✕
              </button>
            </div>
            <div style={{ flex: 1, overflowY: 'auto', padding: '0 24px' }}>
              <table className="stack-table sku-table">
                <thead style={{ position: 'sticky', top: 0, background: 'white', zIndex: 10 }}>
                  <tr>
                    <th>Tanggal</th>
                    <th style={{ textAlign: 'right' }}>Total Unit</th>
                    <th style={{ textAlign: 'right' }}>Revenue (Rp)</th>
                  </tr>
                </thead>
                <tbody>
                  {[...trendData].reverse().slice((trendPage - 1) * itemsPerPage, trendPage * itemsPerPage).map((item, idx) => (
                    <tr key={idx}>
                      <td style={{ fontWeight: '600' }}>{item.tanggal.split('-').reverse().join('/')}</td>
                      <td style={{ textAlign: 'right' }}>{item.total_qty.toLocaleString('id-ID')}</td>
                      <td style={{ textAlign: 'right', fontWeight: '700', color: '#3b82f6' }}>
                        Rp {item.revenue.toLocaleString('id-ID')}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div style={{ padding: '16px 24px', borderTop: '1px solid #f1f5f9', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <div style={{ fontSize: '12px', color: '#64748b' }}>
                Halaman {trendPage} dari {Math.ceil(trendData.length / itemsPerPage)}
              </div>
              <div style={{ display: 'flex', gap: '8px' }}>
                <button
                  disabled={trendPage === 1}
                  onClick={() => setTrendPage(p => p - 1)}
                  style={{ padding: '6px 12px', borderRadius: '6px', border: '1px solid #e2e8f0', background: trendPage === 1 ? '#f8fafc' : 'white', cursor: trendPage === 1 ? 'not-allowed' : 'pointer', fontSize: '12px' }}
                >
                  Prev
                </button>
                <button
                  disabled={trendPage >= Math.ceil(trendData.length / itemsPerPage)}
                  onClick={() => setTrendPage(p => p + 1)}
                  style={{ padding: '6px 12px', borderRadius: '6px', border: '1px solid #e2e8f0', background: trendPage >= Math.ceil(trendData.length / itemsPerPage) ? '#f8fafc' : 'white', cursor: trendPage >= Math.ceil(trendData.length / itemsPerPage) ? 'not-allowed' : 'pointer', fontSize: '12px' }}
                >
                  Next
                </button>
                <button
                  onClick={() => setShowTrendModal(false)}
                  className="login-btn"
                  style={{ padding: '6px 16px', fontSize: '12px', marginLeft: '8px' }}
                >
                  Tutup
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Specific Date Detail Modal */}
      <DateDetailModal
        show={showDateModal}
        onClose={() => setShowDateModal(false)}
        date={selectedDate}
        details={dateDetails}
        loading={loadingDetails}
        currentPage={datePage}
        onPageChange={setDatePage}
        itemsPerPage={itemsPerPage}
      />
      <CityDetailModal
        show={showCityModal}
        onClose={() => setShowCityModal(false)}
        data={cityData}
        searchTerm={citySearchTerm}
        onSearchChange={setCitySearchTerm}
        currentPage={cityCurrentPage}
        onPageChange={setCityCurrentPage}
        sortConfig={citySortConfig}
        onSortChange={setCitySortConfig}
        formatIDR={formatIDR}
      />
      <EditProfileModal
        show={showEditProfileModal}
        onClose={() => setShowEditProfileModal(false)}
        authFetch={authFetch}
      />
      <ChangePasswordModal
        show={showChangePasswordModal}
        onClose={() => setShowChangePasswordModal(false)}
        authFetch={authFetch}
      />
    </>
  );
}

// Sub-component for City Detail Modal
function CityDetailModal({ show, onClose, data, searchTerm, onSearchChange, currentPage, onPageChange, sortConfig, onSortChange, formatIDR }: any) {
  if (!show) return null;

  const itemsPerPage = 8;

  // Filter
  const safeData = Array.isArray(data) ? data : [];
  const filteredData = safeData.filter(item =>
    item && item.city && item.city.toLowerCase().includes(searchTerm.toLowerCase())
  );

  // Sort
  const sortedData = [...filteredData].sort((a, b) => {
    if (a[sortConfig.key] < b[sortConfig.key]) return sortConfig.direction === 'asc' ? -1 : 1;
    if (a[sortConfig.key] > b[sortConfig.key]) return sortConfig.direction === 'asc' ? 1 : -1;
    return 0;
  });

  // Pagination
  const totalPages = Math.ceil(sortedData.length / itemsPerPage);
  const currentItems = sortedData.slice((currentPage - 1) * itemsPerPage, currentPage * itemsPerPage);

  const handleSort = (key: any) => {
    let direction = 'asc';
    if (sortConfig.key === key && sortConfig.direction === 'asc') {
      direction = 'desc';
    }
    onSortChange({ key, direction });
    onPageChange(1);
  };

  return (
    <div style={{
      position: 'fixed', top: 0, left: 0, right: 0, bottom: 0,
      background: 'rgba(15,23,42,0.6)', backdropFilter: 'blur(4px)',
      display: 'flex', alignItems: 'center', justifyContent: 'center',
      zIndex: 11000, padding: '20px'
    }} onClick={onClose}>
      <div style={{
        background: 'white', width: '100%', maxHeight: '85vh', maxWidth: '600px',
        borderRadius: '24px', boxShadow: '0 25px 50px -12px rgba(0,0,0,0.25)',
        display: 'flex', flexDirection: 'column', overflow: 'hidden'
      }} onClick={(e) => e.stopPropagation()}>

        <div style={{ padding: '20px', borderBottom: '1px solid #f1f5f9', background: '#f8fafc' }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '16px' }}>
            <div>
              <h3 style={{ fontSize: '18px', fontWeight: '800', color: '#0f172a', margin: 0 }}>Detail Revenue per Kota</h3>
              <p style={{ fontSize: '12px', color: '#64748b', margin: '4px 0 0 0' }}>Analisa sebaran pasar di seluruh kota terdeteksi.</p>
            </div>
            <button onClick={onClose} style={{ padding: '8px', borderRadius: '8px', border: 'none', background: '#fff', cursor: 'pointer', boxShadow: '0 1px 2px rgba(0,0,0,0.05)' }}>✕</button>
          </div>

          <div style={{ position: 'relative' }}>
            <input
              type="text"
              placeholder="Cari kota..."
              value={searchTerm}
              onChange={(e) => { onSearchChange(e.target.value); onPageChange(1); }}
              style={{ width: '100%', padding: '10px 12px', borderRadius: '10px', border: '1px solid #e2e8f0', fontSize: '13px', outline: 'none' }}
            />
          </div>
        </div>

        <div style={{ flex: 1, overflowY: 'auto', padding: '0' }}>
          <table className="stack-table sku-table" style={{ fontSize: '13px' }}>
            <thead style={{ position: 'sticky', top: 0, background: 'white', zIndex: 10 }}>
              <tr>
                <th onClick={() => handleSort('city')} style={{ cursor: 'pointer' }}>
                  Kota {sortConfig.key === 'city' && (sortConfig.direction === 'asc' ? '↑' : '↓')}
                </th>
                <th onClick={() => handleSort('revenue')} style={{ cursor: 'pointer', textAlign: 'right' }}>
                  Revenue {sortConfig.key === 'revenue' && (sortConfig.direction === 'asc' ? '↑' : '↓')}
                </th>
              </tr>
            </thead>
            <tbody>
              {currentItems.length > 0 ? (
                currentItems.map((item, i) => (
                  <tr key={i}>
                    <td style={{ fontWeight: '600' }}>{item.city}</td>
                    <td style={{ textAlign: 'right', fontWeight: '800', color: '#3b82f6' }}>
                      {formatIDR(item.revenue)}
                    </td>
                  </tr>
                ))
              ) : (
                <tr>
                  <td colSpan={2} style={{ textAlign: 'center', padding: '40px', color: '#64748b' }}>Data tidak ditemukan</td>
                </tr>
              )}
            </tbody>
          </table>
        </div>

        <div style={{ padding: '16px 20px', borderTop: '1px solid #f1f5f9', background: '#f8fafc', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <div style={{ fontSize: '12px', color: '#64748b' }}>
            Total <b>{sortedData.length}</b> kota
          </div>
          <div style={{ display: 'flex', gap: '8px', alignItems: 'center' }}>
            {totalPages > 1 && (
              <>
                <button
                  disabled={currentPage === 1}
                  onClick={() => onPageChange(currentPage - 1)}
                  style={{ padding: '6px 12px', borderRadius: '8px', border: '1px solid #e2e8f0', background: 'white', cursor: currentPage === 1 ? 'not-allowed' : 'pointer', fontSize: '12px' }}
                >
                  Prev
                </button>
                <span style={{ fontSize: '12px', fontWeight: '600' }}>{currentPage} / {totalPages}</span>
                <button
                  disabled={currentPage >= totalPages}
                  onClick={() => onPageChange(currentPage + 1)}
                  style={{ padding: '6px 12px', borderRadius: '8px', border: '1px solid #e2e8f0', background: 'white', cursor: currentPage >= totalPages ? 'not-allowed' : 'pointer', fontSize: '12px' }}
                >
                  Next
                </button>
              </>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

// Sub-component for Date Detail Modal
function DateDetailModal({ show, onClose, date, details, loading, currentPage, onPageChange, itemsPerPage }: any) {
  if (!show) return null;

  const totalPages = Math.ceil(details.length / itemsPerPage);
  const currentItems = details.slice((currentPage - 1) * itemsPerPage, currentPage * itemsPerPage);

  return (
    <div style={{
      position: 'fixed',
      top: 0, left: 0, right: 0, bottom: 0,
      background: 'rgba(15,23,42,0.6)',
      backdropFilter: 'blur(4px)',
      display: 'flex',
      alignItems: 'center',
      justifyContent: 'center',
      zIndex: 11000,
      padding: '20px'
    }} onClick={onClose}>
      <div style={{
        background: 'white',
        width: '100%',
        maxHeight: '70vh',
        maxWidth: '500px',
        borderRadius: '24px',
        boxShadow: '0 25px 50px -12px rgba(0,0,0,0.25)',
        display: 'flex',
        flexDirection: 'column',
        overflow: 'hidden'
      }} onClick={(e) => e.stopPropagation()}>
        <div style={{ padding: '20px', borderBottom: '1px solid #f1f5f9', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <div>
            <h3 style={{ fontSize: '16px', fontWeight: '800', color: '#0f172a' }}>Detail Produk {date?.split('-').reverse().join('/')}</h3>
            <p style={{ fontSize: '12px', color: '#64748b' }}>Daftar produk yang terjual pada tanggal ini.</p>
          </div>
          <button onClick={onClose} style={{ padding: '6px', borderRadius: '6px', border: 'none', background: '#f1f5f9', cursor: 'pointer' }}>✕</button>
        </div>

        <div style={{ flex: 1, overflowY: 'auto', padding: '0 20px' }}>
          {loading ? (
            <div style={{ padding: '40px', textAlign: 'center', color: '#64748b' }}>Memuat data produk...</div>
          ) : details.length === 0 ? (
            <div style={{ padding: '40px', textAlign: 'center', color: '#64748b' }}>Tidak ada data produk untuk tanggal ini.</div>
          ) : (
            <table className="stack-table sku-table" style={{ fontSize: '12px' }}>
              <thead style={{ position: 'sticky', top: 0, background: 'white', zIndex: 10 }}>
                <tr>
                  <th>Produk / Variasi</th>
                  <th style={{ textAlign: 'right' }}>Qty</th>
                  <th style={{ textAlign: 'right' }}>Revenue</th>
                </tr>
              </thead>
              <tbody>
                {currentItems.map((item: any, i: any) => (
                  <tr key={i}>
                    <td>
                      <div style={{ fontWeight: '600' }}>{item.nama_produk}</div>
                      <div style={{ color: '#64748b', fontSize: '10px' }}>{item.nama_variasi}</div>
                    </td>
                    <td style={{ textAlign: 'right' }}>{item.qty}</td>
                    <td style={{ textAlign: 'right', fontWeight: '700', color: '#3b82f6' }}>
                      Rp {item.revenue.toLocaleString('id-ID')}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>

        <div style={{ padding: '12px 20px', borderTop: '1px solid #f1f5f9', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <div style={{ fontSize: '11px', color: '#64748b' }}>
            {details.length > 0 && `Hal ${currentPage} dari ${totalPages}`}
          </div>
          <div style={{ display: 'flex', gap: '8px' }}>
            {details.length > itemsPerPage && (
              <>
                <button
                  disabled={currentPage === 1}
                  onClick={() => onPageChange(currentPage - 1)}
                  style={{ padding: '4px 10px', borderRadius: '6px', border: '1px solid #e2e8f0', background: currentPage === 1 ? '#f8fafc' : 'white', cursor: currentPage === 1 ? 'not-allowed' : 'pointer', fontSize: '11px' }}
                >
                  Prev
                </button>
                <button
                  disabled={currentPage >= totalPages}
                  onClick={() => onPageChange(currentPage + 1)}
                  style={{ padding: '4px 10px', borderRadius: '6px', border: '1px solid #e2e8f0', background: currentPage >= totalPages ? '#f8fafc' : 'white', cursor: currentPage >= totalPages ? 'not-allowed' : 'pointer', fontSize: '11px' }}
                >
                  Next
                </button>
              </>
            )}
            <button onClick={onClose} className="login-btn" style={{ padding: '4px 12px', fontSize: '11px' }}>Tutup</button>
          </div>
        </div>
      </div>
    </div>
  );
}

function EditProfileModal({ show, onClose, authFetch }: any) {
  const [fullName, setFullName] = useState('');
  const [phone, setPhone] = useState('');
  const [shopName, setShopName] = useState('');
  const [loading, setLoading] = useState(false);
  const [message, setMessage] = useState('');

  useEffect(() => {
    if (!show || !authFetch) return;
    setLoading(true);
    authFetch('/api/v1/me/profile')
      .then(async (res: any) => {
        if (!res.ok) {
          console.warn('Backend server belum direstart dengan endpoint baru');
          return {};
        }
        return res.json();
      })
      .then((data: any) => {
        setFullName(data.full_name || '');
        setPhone(data.phone || '');
        setShopName(data.shop_name || '');
      })
      .catch((err: any) => console.error(err))
      .finally(() => setLoading(false));
  }, [show, authFetch]);

  const handleSubmit = async (e: any) => {
    e.preventDefault();
    setLoading(true);
    setMessage('');
    try {
      const res = await authFetch('/api/v1/me/profile', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ full_name: fullName, phone, shop_name: shopName })
      });
      let data;
      try {
        data = await res.json();
      } catch (err: any) {
        throw new Error('Server backend belum direstart dengan rute baru. Silakan restart proses server Go (localhost:8080) Anda.');
      }
      if (!res.ok) throw new Error(data?.error || 'Gagal memperbarui profil');
      setMessage('Profil berhasil diperbarui!');
      setTimeout(onClose, 1500);
    } catch (err: any) {
      setMessage(err.message);
    } finally {
      setLoading(false);
    }
  };

  if (!show) return null;

  return (
    <div style={{ position: 'fixed', top: 0, left: 0, right: 0, bottom: 0, background: 'rgba(15,23,42,0.6)', backdropFilter: 'blur(4px)', display: 'flex', alignItems: 'center', justifyContent: 'center', zIndex: 12000, padding: '20px' }} onClick={onClose}>
      <div style={{ background: 'white', width: '100%', maxWidth: '400px', borderRadius: '24px', boxShadow: '0 25px 50px -12px rgba(0,0,0,0.25)', overflow: 'hidden', padding: '24px' }} onClick={e => e.stopPropagation()}>
        <h3 style={{ fontSize: '18px', fontWeight: '800', color: '#0f172a', marginBottom: '16px' }}>Edit Profil</h3>
        {message && <div style={{ padding: '10px', marginBottom: '16px', borderRadius: '8px', background: message.includes('berhasil') ? '#ecfdf5' : '#fef2f2', color: message.includes('berhasil') ? '#10b981' : '#ef4444', fontSize: '13px' }}>{message}</div>}
        <form onSubmit={handleSubmit} style={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>
          <div>
            <label style={{ fontSize: '12px', fontWeight: '600', color: '#475569', marginBottom: '4px', display: 'block' }}>Nama Lengkap</label>
            <input type="text" value={fullName} onChange={e => setFullName(e.target.value)} style={{ width: '100%', padding: '10px 12px', borderRadius: '10px', border: '1px solid #e2e8f0', fontSize: '13px', outline: 'none' }} />
          </div>
          <div>
            <label style={{ fontSize: '12px', fontWeight: '600', color: '#475569', marginBottom: '4px', display: 'block' }}>Nama Toko</label>
            <input type="text" value={shopName} onChange={e => setShopName(e.target.value)} style={{ width: '100%', padding: '10px 12px', borderRadius: '10px', border: '1px solid #e2e8f0', fontSize: '13px', outline: 'none' }} />
          </div>
          <div>
            <label style={{ fontSize: '12px', fontWeight: '600', color: '#475569', marginBottom: '4px', display: 'block' }}>Nomor Telepon</label>
            <input type="text" value={phone} onChange={e => setPhone(e.target.value)} style={{ width: '100%', padding: '10px 12px', borderRadius: '10px', border: '1px solid #e2e8f0', fontSize: '13px', outline: 'none' }} />
          </div>
          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '8px', marginTop: '8px' }}>
            <button type="button" onClick={onClose} style={{ padding: '8px 16px', borderRadius: '10px', border: '1px solid #e2e8f0', background: 'white', fontSize: '13px', cursor: 'pointer' }}>Batal</button>
            <button type="submit" disabled={loading} style={{ padding: '8px 16px', borderRadius: '10px', border: 'none', background: '#3b82f6', color: 'white', fontSize: '13px', fontWeight: '600', cursor: 'pointer' }}>{loading ? 'Menyimpan...' : 'Simpan'}</button>
          </div>
        </form>
      </div>
    </div>
  );
}

function ChangePasswordModal({ show, onClose, authFetch }: any) {
  const [oldPassword, setOldPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [loading, setLoading] = useState(false);
  const [message, setMessage] = useState('');

  const handleSubmit = async (e: any) => {
    e.preventDefault();
    setLoading(true);
    setMessage('');
    try {
      const res = await authFetch('/api/v1/me/password', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ old_password: oldPassword, new_password: newPassword })
      });
      let data;
      try {
        data = await res.json();
      } catch (err: any) {
        throw new Error('Server backend belum direstart dengan rute baru. Silakan restart proses server Go (localhost:8080) Anda.');
      }
      if (!res.ok) throw new Error(data?.error || 'Gagal mengubah password');
      setMessage('Password berhasil diubah!');
      setTimeout(() => { onClose(); setOldPassword(''); setNewPassword(''); setShowPassword(false); }, 1500);
    } catch (err: any) {
      setMessage(err.message);
    } finally {
      setLoading(false);
    }
  };

  if (!show) return null;

  return (
    <div style={{ position: 'fixed', top: 0, left: 0, right: 0, bottom: 0, background: 'rgba(15,23,42,0.6)', backdropFilter: 'blur(4px)', display: 'flex', alignItems: 'center', justifyContent: 'center', zIndex: 12000, padding: '20px' }} onClick={onClose}>
      <div style={{ background: 'white', width: '100%', maxWidth: '400px', borderRadius: '24px', boxShadow: '0 25px 50px -12px rgba(0,0,0,0.25)', overflow: 'hidden', padding: '24px' }} onClick={e => e.stopPropagation()}>
        <h3 style={{ fontSize: '18px', fontWeight: '800', color: '#0f172a', marginBottom: '16px' }}>Change Password</h3>
        {message && <div style={{ padding: '10px', marginBottom: '16px', borderRadius: '8px', background: message.includes('berhasil') ? '#ecfdf5' : '#fef2f2', color: message.includes('berhasil') ? '#10b981' : '#ef4444', fontSize: '13px' }}>{message}</div>}
        <form onSubmit={handleSubmit} style={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>
          <div>
            <label style={{ fontSize: '12px', fontWeight: '600', color: '#475569', marginBottom: '4px', display: 'block' }}>Password Lama</label>
            <div style={{ position: 'relative' }}>
              <input type={showPassword ? "text" : "password"} value={oldPassword} onChange={e => setOldPassword(e.target.value)} style={{ width: '100%', padding: '10px 36px 10px 12px', borderRadius: '10px', border: '1px solid #e2e8f0', fontSize: '13px', outline: 'none' }} required />
              <button type="button" onClick={() => setShowPassword(!showPassword)} style={{ position: 'absolute', right: '10px', top: '50%', transform: 'translateY(-50%)', background: 'none', border: 'none', cursor: 'pointer', fontSize: '16px', display: 'flex', alignItems: 'center' }}>
                {showPassword ? '🐵' : '🙈'}
              </button>
            </div>
          </div>
          <div>
            <label style={{ fontSize: '12px', fontWeight: '600', color: '#475569', marginBottom: '4px', display: 'block' }}>Password Baru</label>
            <div style={{ position: 'relative' }}>
              <input type={showPassword ? "text" : "password"} value={newPassword} onChange={e => setNewPassword(e.target.value)} style={{ width: '100%', padding: '10px 36px 10px 12px', borderRadius: '10px', border: '1px solid #e2e8f0', fontSize: '13px', outline: 'none' }} required minLength={8} />
              <button type="button" onClick={() => setShowPassword(!showPassword)} style={{ position: 'absolute', right: '10px', top: '50%', transform: 'translateY(-50%)', background: 'none', border: 'none', cursor: 'pointer', fontSize: '16px', display: 'flex', alignItems: 'center' }}>
                {showPassword ? '🐵' : '🙈'}
              </button>
            </div>
          </div>

          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '8px', marginTop: '8px' }}>
            <button type="button" onClick={onClose} style={{ padding: '8px 16px', borderRadius: '10px', border: '1px solid #e2e8f0', background: 'white', fontSize: '13px', cursor: 'pointer' }}>Batal</button>
            <button type="submit" disabled={loading} style={{ padding: '8px 16px', borderRadius: '10px', border: 'none', background: '#3b82f6', color: 'white', fontSize: '13px', fontWeight: '600', cursor: 'pointer' }}>{loading ? 'Menyimpan...' : 'Simpan'}</button>
          </div>
        </form>
      </div>
    </div>
  );
}

