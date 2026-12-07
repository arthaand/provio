"use client";

import { useEffect } from 'react';
import { useRouter } from 'next/navigation';

export default function RedirectPage() {
  const router = useRouter();

  useEffect(() => {
    router.replace('/insight/profitos/clustering');
  }, [router]);

  return (
    <div style={{ display: 'flex', height: '80vh', alignItems: 'center', justifyContent: 'center', color: '#64748b', fontSize: '13px', fontWeight: '600' }}>
      Mengalihkan ke halaman segmentasi terpadu...
    </div>
  );
}
