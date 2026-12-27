"use client";
import React, { useEffect, useRef, useState } from 'react';
import { usePathname } from 'next/navigation';
import html2canvas from 'html2canvas';
import { insightPageMeta } from '@/features/insight/page-meta';
import { useSellerStores } from '@/lib/enterprise/seller-store-context';
import { translateUI, useLocale } from '@/lib/i18n';

/** Store scope of the Insight analytics; the same switch as the SENTRIX toolbar. */
function InsightStorePicker() {
  const { t } = useLocale();
  const { visibleStores, selectedStoreScope, setSelectedStoreScope, canViewAllStores } = useSellerStores();
  const stores = visibleStores.filter((st) => /^[0-9a-f-]{36}$/i.test(st.id));
  if (stores.length === 0) return null;
  return (
    <label className="pv-topbar-store" title={t("Batasi analitik ke satu Seller Store", "Limit analytics to one Seller Store")}>
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d="M3 9l1.5-5h15L21 9" /><path d="M4 9v11h16V9" /><path d="M9 20v-6h6v6" />
      </svg>
      <select
        aria-label={t("Pilih store untuk analitik Insight", "Select store for Insight analytics")}
        value={selectedStoreScope}
        onChange={(e) => setSelectedStoreScope(e.target.value)}
      >
        {canViewAllStores && <option value="ALL">{t("Semua Store", "All Stores")}</option>}
        {stores.map((st) => (
          <option key={st.id} value={st.storeCode}>{st.storeCode} · {st.storeName}</option>
        ))}
      </select>
    </label>
  );
}

/**
 * Page header of every PROViO Insight page, styled like the SENTRIX page header:
 * module, title and description on the left, page actions and the report download
 * on the right. Account menu and logout live in the SENTRIX toolbar.
 */
/**
 * @param {{ title?: string, subtitle?: string, children?: import("react").ReactNode, hideDownload?: boolean }} props
 */
export type TopbarProps = {
  title?: string;
  subtitle?: string;
  children?: React.ReactNode;
  hideDownload?: boolean;
};

export default function Topbar({ title, subtitle, children, hideDownload = false }: TopbarProps) {
  const { locale, tr } = useLocale();
  const meta = insightPageMeta(usePathname(), title, subtitle);
  const menuRef = useRef<HTMLDivElement | null>(null);
  const [showDownloadDropdown, setShowDownloadDropdown] = useState(false);
  const [downloading, setDownloading] = useState(false);
  const [showPdfModal, setShowPdfModal] = useState(false);
  const [pdfPassword, setPdfPassword] = useState('');
  const [passwordEnabled, setPasswordEnabled] = useState(false);

  // Close the download menu on an outside click or Escape, like a macOS menu.
  useEffect(() => {
    if (!showDownloadDropdown) return;
    const onPointer = (e: MouseEvent) => {
      if (menuRef.current && e.target instanceof Node && !menuRef.current.contains(e.target)) {
        setShowDownloadDropdown(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setShowDownloadDropdown(false);
    };
    document.addEventListener('mousedown', onPointer);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onPointer);
      document.removeEventListener('keydown', onKey);
    };
  }, [showDownloadDropdown]);

  const handleDownload = async (format: string, password = '') => {
    setDownloading(true);
    try {
      const topbarEl = document.querySelector('.db-topbar');

      const element = document.getElementById('executive-report-card') || document.querySelector('.executive-report-card') || document.querySelector('.db-content') || document.querySelector('.product-upload-container') || (topbarEl ? topbarEl.nextElementSibling : null) || document.body;
      if (!element) throw new Error('Target elemen tidak ditemukan');

      const canvas = await html2canvas(element as HTMLElement, {
        scale: 2,
        useCORS: true,
        logging: false
      });

      const canvasW = canvas.width;
      const canvasH = canvas.height;
      const image = canvas.toDataURL('image/png');
      // Release 30-60MB backing bitmap immediately after PNG serialization
      canvas.width = 0;
      canvas.height = 0;
      const filename = `PROViO-${meta.title.replace(/[^a-zA-Z0-9]/g, '_')}-${new Date().toISOString().slice(0, 10)}`;

      if (format === 'pdf') {
        const { jsPDF } = await import('jspdf');

        const pdfOptions: Record<string, unknown> = {
          orientation: 'p',
          unit: 'mm',
          format: 'a4'
        };

        if (password) {
          pdfOptions.encryption = {
            userPassword: password,
            ownerPassword: password,
            userPermissions: ['print', 'copy']
          };
        }

        const pdf = new jsPDF(pdfOptions);

        const imgWidth = 210;
        const pageHeight = 295;
        const imgHeight = (canvasH * imgWidth) / Math.max(1, canvasW);
        let heightLeft = imgHeight;
        let position = 0;

        pdf.addImage(image, 'PNG', 0, position, imgWidth, imgHeight);
        heightLeft -= pageHeight;

        while (heightLeft >= 0) {
          position = heightLeft - imgHeight;
          pdf.addPage();
          pdf.addImage(image, 'PNG', 0, position, imgWidth, imgHeight);
          heightLeft -= pageHeight;
        }

        pdf.save(`${filename}.pdf`);
      } else {
        const link = document.createElement('a');
        link.href = image;
        link.download = `${filename}.png`;
        link.click();
      }
    } catch (err: any) {
      console.error('Download error:', err);
      alert('Gagal mendownload: ' + err.message);
    } finally {
      setDownloading(false);
    }
  };

  return (
    <>
      {/* The PDF dialog comes first so the page content always follows the header directly. */}
      {showPdfModal && (
        <div style={{
          position: 'fixed',
          top: 0,
          left: 0,
          width: '100vw',
          height: '100vh',
          backgroundColor: 'rgba(15, 23, 42, 0.6)',
          backdropFilter: 'blur(8px)',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          zIndex: 2000
        }}>
          <div style={{
            background: 'white',
            width: '420px',
            borderRadius: '16px',
            padding: '24px',
            boxShadow: '0 25px 50px -12px rgba(0, 0, 0, 0.25)',
            border: '1px solid #e2e8f0'
          }}>
            {/* Header */}
            <div style={{ display: 'flex', alignItems: 'center', gap: '12px', marginBottom: '16px' }}>
              <div style={{
                width: '40px',
                height: '40px',
                borderRadius: '10px',
                background: 'rgba(79, 70, 229, 0.1)',
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                fontSize: '20px'
              }}>
                🔒
              </div>
              <div>
                <h3 style={{ margin: 0, fontSize: '16px', color: '#0f172a', fontWeight: '700' }}>{tr("insight.pdfSecurityTitle")}</h3>
                <p style={{ margin: 0, fontSize: '12px', color: '#64748b' }}>{tr("insight.pdfSecurityDesc")}</p>
              </div>
            </div>

            {/* Selection */}
            <div style={{ display: 'flex', flexDirection: 'column', gap: '12px', marginBottom: '20px' }}>
              <div
                onClick={() => setPasswordEnabled(false)}
                style={{
                  padding: '12px 16px',
                  borderRadius: '10px',
                  border: `1px solid ${!passwordEnabled ? '#4f46e5' : '#e2e8f0'}`,
                  background: !passwordEnabled ? 'rgba(79, 70, 229, 0.04)' : 'white',
                  cursor: 'pointer',
                  display: 'flex',
                  alignItems: 'center',
                  gap: '12px',
                  transition: 'all 0.2s'
                }}
              >
                <input
                  type="radio"
                  checked={!passwordEnabled}
                  onChange={() => setPasswordEnabled(false)}
                  style={{ cursor: 'pointer' }}
                />
                <div>
                  <div style={{ fontSize: '13.5px', fontWeight: '600', color: '#334155' }}>{tr("insight.pdfNoPassword")}</div>
                  <div style={{ fontSize: '11px', color: '#64748b' }}>{tr("insight.pdfNoPasswordDesc")}</div>
                </div>
              </div>

              <div
                onClick={() => setPasswordEnabled(true)}
                style={{
                  padding: '12px 16px',
                  borderRadius: '10px',
                  border: `1px solid ${passwordEnabled ? '#4f46e5' : '#e2e8f0'}`,
                  background: passwordEnabled ? 'rgba(79, 70, 229, 0.04)' : 'white',
                  cursor: 'pointer',
                  display: 'flex',
                  alignItems: 'center',
                  gap: '12px',
                  transition: 'all 0.2s'
                }}
              >
                <input
                  type="radio"
                  checked={passwordEnabled}
                  onChange={() => setPasswordEnabled(true)}
                  style={{ cursor: 'pointer' }}
                />
                <div>
                  <div style={{ fontSize: '13.5px', fontWeight: '600', color: '#334155' }}>{tr("insight.pdfWithPassword")}</div>
                  <div style={{ fontSize: '11px', color: '#64748b' }}>{tr("insight.pdfWithPasswordDesc")}</div>
                </div>
              </div>
            </div>

            {/* Password Input (conditional) */}
            {passwordEnabled && (
              <div style={{ marginBottom: '20px' }}>
                <label style={{ display: 'block', fontSize: '12.5px', fontWeight: '600', color: '#475569', marginBottom: '6px' }}>
                  {tr("insight.pdfPasswordLabel")}
                </label>
                <input
                  type="password"
                  value={pdfPassword}
                  onChange={(e) => setPdfPassword(e.target.value)}
                  placeholder={tr("insight.pdfPasswordPlaceholder")}
                  style={{
                    width: '100%',
                    padding: '10px 12px',
                    borderRadius: '8px',
                    border: '1px solid #cbd5e1',
                    fontSize: '13.5px',
                    outline: 'none',
                    boxSizing: 'border-box'
                  }}
                  autoFocus
                />
                <span style={{ display: 'block', fontSize: '11px', color: '#ef4444', marginTop: '6px' }}>
                  {tr("insight.pdfPasswordWarn")}
                </span>
              </div>
            )}

            {/* Actions */}
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '10px' }}>
              <button
                onClick={() => {
                  setShowPdfModal(false);
                  setPdfPassword('');
                  setPasswordEnabled(false);
                }}
                style={{
                  padding: '9px 16px',
                  borderRadius: '8px',
                  border: '1px solid #cbd5e1',
                  background: 'white',
                  color: '#475569',
                  fontSize: '13px',
                  fontWeight: '600',
                  cursor: 'pointer'
                }}
              >
                {tr("insight.pdfCancel")}
              </button>
              <button
                onClick={() => {
                  setShowPdfModal(false);
                  const pwd = passwordEnabled ? pdfPassword : '';
                  setTimeout(() => {
                    handleDownload('pdf', pwd);
                  }, 150);
                  setPdfPassword('');
                  setPasswordEnabled(false);
                }}
                disabled={passwordEnabled && !pdfPassword.trim()}
                style={{
                  padding: '9px 16px',
                  borderRadius: '8px',
                  border: 'none',
                  background: (passwordEnabled && !pdfPassword.trim()) ? '#cbd5e1' : 'linear-gradient(135deg, #4f46e5 0%, #7c3aed 100%)',
                  color: 'white',
                  fontSize: '13px',
                  fontWeight: '600',
                  cursor: (passwordEnabled && !pdfPassword.trim()) ? 'not-allowed' : 'pointer',
                  boxShadow: (passwordEnabled && !pdfPassword.trim()) ? 'none' : '0 4px 10px rgba(79, 70, 229, 0.2)'
                }}
              >
                {tr("insight.pdfExport")}
              </button>
            </div>
          </div>
        </div>
      )}
      <header className="db-topbar pv-topbar">
        <div className="pv-topbar-text">
          <p className="pv-topbar-eyebrow">
            <span className="pv-topbar-dot" style={{ background: meta.module.color }} aria-hidden="true" />
            {meta.module.name}
          </p>
          <h1>{translateUI(meta.title, locale)}</h1>
          {meta.subtitle && <p className="pv-topbar-subtitle">{translateUI(meta.subtitle, locale)}</p>}
        </div>
        <div className="pv-topbar-actions">
          <InsightStorePicker />
          {children}

          {!hideDownload && (
            <div className="pv-menu-anchor" ref={menuRef}>
              <button
                type="button"
                className="pv-topbar-btn"
                onClick={() => setShowDownloadDropdown((open) => !open)}
                disabled={downloading}
                aria-haspopup="menu"
                aria-expanded={showDownloadDropdown}
              >
                <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                  <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
                  <polyline points="7 10 12 15 17 10" />
                  <line x1="12" y1="15" x2="12" y2="3" />
                </svg>
                {downloading ? tr("insight.preparingBtn") : tr("insight.downloadBtn")}
                <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" className="pv-topbar-chevron">
                  <polyline points="6 9 12 15 18 9" />
                </svg>
              </button>

              {showDownloadDropdown && (
                <div className="pv-menu" role="menu">
                  <button
                    type="button"
                    role="menuitem"
                    className="pv-menu-item"
                    onClick={() => { setShowDownloadDropdown(false); handleDownload('png'); }}
                  >
                    <span className="pv-menu-icon" style={{ background: '#007AFF' }} aria-hidden="true">
                      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><rect x="3" y="3" width="18" height="18" rx="2" /><circle cx="9" cy="9" r="2" /><path d="m21 15-5-5L5 21" /></svg>
                    </span>
                    <span className="pv-menu-text">
                      <span className="pv-menu-label">{tr("insight.downloadPng")}</span>
                      <span className="pv-menu-hint">{tr("insight.downloadPngHint")}</span>
                    </span>
                  </button>
                  <button
                    type="button"
                    role="menuitem"
                    className="pv-menu-item"
                    onClick={() => { setShowDownloadDropdown(false); setShowPdfModal(true); setPasswordEnabled(false); }}
                  >
                    <span className="pv-menu-icon" style={{ background: '#34C759' }} aria-hidden="true">
                      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z" /><polyline points="14 2 14 8 20 8" /><line x1="8" y1="13" x2="16" y2="13" /><line x1="8" y1="17" x2="13" y2="17" /></svg>
                    </span>
                    <span className="pv-menu-text">
                      <span className="pv-menu-label">{tr("insight.downloadPdf")}</span>
                      <span className="pv-menu-hint">{tr("insight.downloadPdfHint")}</span>
                    </span>
                  </button>
                </div>
              )}
            </div>
          )}
        </div>
      </header>
    </>
  );
}
