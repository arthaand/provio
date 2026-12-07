"use client";
import React from 'react';

export default function DownloadFooter() {
  const currentFormattedDate = () => {
    return new Date().toLocaleDateString('id-ID', {
      day: 'numeric',
      month: 'long',
      year: 'numeric',
      hour: '2-digit',
      minute: '2-digit'
    }) + ' WIB';
  };

  return (
    <div style={{ marginTop: '32px' }}>
      {/* Branded PROViO Footer (Captured in screenshot / visible on screen) */}
      <div
        className="provio-branding-footer"
        style={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          padding: '24px 8px 8px 8px',
          marginTop: '24px',
          borderTop: '1px solid #cbd5e1',
          color: '#94a3b8',
          fontSize: '11px',
          fontWeight: '600',
          fontFamily: 'Inter, system-ui, sans-serif'
        }}
      >
        <span style={{ display: 'flex', alignItems: 'center', gap: '6px' }}>
          <span style={{ color: '#1e40af', fontWeight: '800' }}>PROViO™</span>
          <span>• Decision Intelligence Platform</span>
        </span>
        <span>Laporan Dibuat: {currentFormattedDate()}</span>
      </div>
    </div>
  );
}
