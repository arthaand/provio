"use client";

import { Edit3, ExternalLink, Globe, Mail, Phone, Plus, Trash2, Users } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useState } from "react";
import {
  ConfirmDialog,
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import {
  usePurchaseMutations,
  usePurchaseOrders,
  useSuppliers,
  type Supplier,
} from "@/features/purchase/api";
import { ErrorBanner } from "@/features/purchase/ui";
import { errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import { formatNumber } from "@/lib/utils/format";

export function SupplierListView() {
  const { t } = useLocale();
  const searchParams = useSearchParams();
  const canWrite = useCan("catalog:write");
  const suppliersQuery = useSuppliers();
  const ordersQuery = usePurchaseOrders();
  const { deleteSupplier } = usePurchaseMutations();

  const suppliers = suppliersQuery.data ?? [];
  // Product categories in use, for the KPI and the filter.
  const categories = Array.from(new Set(suppliers.map((s) => s.productCategory).filter(Boolean))).sort((a, b) =>
    a.localeCompare(b, "id"),
  );
  const purchaseOrders = ordersQuery.data ?? [];
  const [detailTarget, setDetailTarget] = useState<Supplier | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<Supplier | null>(null);
  const detailProductImages = Array.from(
    new Map(
      (detailTarget?.productLinkDetails ?? [])
        .filter((link) => link.productImageUrl)
        .map((link) => [link.productImageUrl!, link]),
    ).values(),
  ).slice(0, 4);
  const [notice, setNotice] = useState<string | null>(searchParams.get("notice"));
  const [error, setError] = useState<string | null>(null);

  async function handleDelete(s: Supplier) {
    setError(null);
    try {
      await deleteSupplier(s.id);
      setNotice(t(`Supplier ${s.name} dihapus.`, `Supplier ${s.name} deleted.`));
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setDeleteTarget(null);
    }
  }

  const columns: TableColumn<Supplier>[] = [
    {
      key: "code",
      header: "Supplier",
      sortValue: (r) => r.name,
      csvValue: (r) => `${r.code} - ${r.name}`,
      render: (r) => {
        const images = Array.from(
          new Map(
            (r.productLinkDetails ?? [])
              .filter((link) => link.productImageUrl)
              .map((link) => [link.productImageUrl!, link]),
          ).values(),
        ).slice(0, 4);

        return (
          <div className="flex min-w-[220px] items-center justify-between gap-3">
            <div className="min-w-0">
              <p className="truncate font-bold text-[#0F172A]">{r.name}</p>
              <p className="font-mono text-[11.5px] text-[#007AFF]">{r.code}</p>
            </div>
            {images.length > 0 && (
              <div className="grid shrink-0 grid-cols-2 gap-1" aria-label={`Gambar produk ${r.name}`}>
                {images.map((link) => (
                  <span
                    key={link.productImageUrl}
                    className="flex h-7 w-7 items-center justify-center overflow-hidden rounded-md border border-[#E2E8F0] bg-white"
                    title={link.productName || link.parentSku}
                  >
                    {/* eslint-disable-next-line @next/next/no-img-element -- master SKU images may be hosted externally */}
                    <img
                      src={link.productImageUrl}
                      alt={link.productName || link.parentSku}
                      className="h-full w-full object-cover"
                    />
                  </span>
                ))}
              </div>
            )}
          </div>
        );
      },
    },
    {
      key: "product",
      header: t("Produk", "Product"),
      sortValue: (r) => r.productCategory || r.productName,
      csvValue: (r) => [r.productName, r.productCategory, ...(r.productLinks ?? [])].filter(Boolean).join(" | "),
      render: (r) =>
        r.productName || r.productCategory ? (
          <div className="max-w-[230px]">
            <p className="truncate font-medium text-[#0F172A]" title={r.productName}>
              {r.productName || "—"}
            </p>
            <p className="truncate text-[11.5px] text-[#64748B]">
              {r.productCategory || t("Tanpa kategori", "Uncategorized")}
              {r.productLinks?.length ? ` · ${r.productLinks.length} ${t("link", "links")}` : ""}
            </p>
          </div>
        ) : (
          <span className="text-[#94A3B8]">—</span>
        ),
    },
    {
      key: "contactPerson",
      header: "Contact Person",
      sortValue: (r) => r.contactPerson,
      csvValue: (r) => [r.contactPerson, r.phone].filter(Boolean).join(" · "),
      render: (r) =>
        r.contactPerson || r.phone ? (
          <div>
            <p className="font-medium text-[#0F172A]">{r.contactPerson || "—"}</p>
            {r.phone && (
              <p className="inline-flex items-center gap-1 text-[11.5px] text-[#64748B]">
                <Phone className="h-3 w-3" />
                {r.phone}
              </p>
            )}
          </div>
        ) : (
          <span className="text-[#94A3B8]">—</span>
        ),
    },
    {
      key: "email",
      header: t("Email & Alamat", "Email & Address"),
      csvValue: (r) => [r.email, r.website, r.address].filter(Boolean).join(" | "),
      render: (r) =>
        r.email || r.website || r.address ? (
          <div className="max-w-[230px]">
            {r.email && (
              <p className="inline-flex items-center gap-1 text-[12px] font-medium text-[#334155]">
                <Mail className="h-3 w-3 text-[#64748B]" />
                {r.email}
              </p>
            )}
            {r.website && (
              <p className="flex items-center gap-1 truncate text-[11.5px] text-[#007AFF]">
                <Globe className="h-3 w-3 shrink-0" />
                <span className="truncate">{r.website.replace(/^https?:\/\//, "")}</span>
              </p>
            )}
            {r.address && <p className="truncate text-[11.5px] text-[#64748B]">{r.address}</p>}
          </div>
        ) : (
          <span className="text-[#94A3B8]">—</span>
        ),
    },
    {
      key: "status",
      header: "Status",
      sortValue: (r) => r.status,
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} />,
    },
    {
      key: "actions",
      header: t("Aksi", "Actions"),
      align: "right",
      render: (r) =>
        canWrite ? (
          <div className="inline-flex items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
            <Link
              href={`/purchase/suppliers/${r.id}/edit`}
              className="inline-flex items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2.5 py-1 text-[11.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
            >
              <Edit3 className="h-3 w-3" />
              <span>Edit</span>
            </Link>
            <button
              type="button"
              onClick={() => setDeleteTarget(r)}
              className="inline-flex items-center gap-1 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2.5 py-1 text-[11.5px] font-semibold text-[#DC2626] hover:bg-[#FEE2E2]"
              aria-label={`Hapus ${r.name}`}
            >
              <Trash2 className="h-3 w-3" />
            </button>
          </div>
        ) : null,
    },
  ];

  const supplierHistory = detailTarget ? purchaseOrders.filter((p) => p.supplierId === detailTarget.id) : [];
  const spend = purchaseOrders.filter((p) => p.status !== "CANCELLED").reduce((s, p) => s + p.totalAmount, 0);

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={t("MANAJEMEN PEMBELIAN · SUPPLIER", "PURCHASE MANAGEMENT · SUPPLIERS")}
        title={t("Supplier", "Suppliers")}
        description={t(
          "Data master pemasok: termin pembayaran, kontak PIC, dan riwayat pembelian per supplier.",
          "Supplier master data: payment terms, contact person, and purchase history per supplier.",
        )}
        actions={
          canWrite && (
            <Link
              href="/purchase/suppliers/new"
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
            >
              <Plus className="h-4 w-4" />
              <span>{t("Tambah Supplier", "Add Supplier")}</span>
            </Link>
          )
        }
      />

      {notice && (
        <div className="flex items-center justify-between rounded-xl border border-[#BBF7D0] bg-[#F0FDF4] px-4 py-2.5 text-[13px] font-medium text-[#166534]">
          <span>{notice}</span>
          <button type="button" onClick={() => setNotice(null)} className="text-xs underline">
            {t("Tutup", "Close")}
          </button>
        </div>
      )}
      <ErrorBanner message={error ?? (suppliersQuery.isError ? errorMessage(suppliersQuery.error) : null)} />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={t("Total Supplier", "Total Suppliers")}
          value={formatNumber(suppliers.length)}
          icon={<Users className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={t("Supplier Aktif", "Active Suppliers")}
          value={formatNumber(suppliers.filter((s) => s.status === "ACTIVE").length)}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label={t("Kategori Produk", "Product Categories")}
          value={formatNumber(categories.length)}
          subtext={`${formatNumber(suppliers.filter((s) => (s.productLinks?.length ?? 0) > 0).length)} ${t(
            "supplier punya link produk",
            "suppliers have product links",
          )}`}
        />
        <EnterpriseKpiCard
          label={t("Total Pembelian (non-batal)", "Total Spend (non-cancelled)")}
          value={formatIDRCompact(spend)}
        />
      </div>

      <EnterpriseDataTable
        autoMobileCard
        data={suppliers}
        columns={columns}
        getRowId={(r) => r.id}
        isLoading={suppliersQuery.isLoading}
        searchPlaceholder={t(
          "Cari supplier, kode, PIC, email, produk, atau kategori...",
          "Search supplier, code, contact, email, product, or category...",
        )}
        searchMatcher={(r, q) =>
          r.name.toLowerCase().includes(q) ||
          r.code.toLowerCase().includes(q) ||
          r.contactPerson.toLowerCase().includes(q) ||
          r.email.toLowerCase().includes(q) ||
          (r.productName ?? "").toLowerCase().includes(q) ||
          (r.productCategory ?? "").toLowerCase().includes(q)
        }
        filters={[
          {
            key: "status",
            label: "Status",
            options: [
              { value: "ACTIVE", label: "Active" },
              { value: "INACTIVE", label: "Inactive" },
              { value: "BLACKLISTED", label: "Blacklisted" },
            ],
          },
          {
            key: "category",
            label: t("Kategori", "Category"),
            options: categories.map((c) => ({ value: c, label: c })),
          },
        ]}
        filterMatcher={(r, f) => {
          if (f.status && f.status !== "ALL" && r.status !== f.status) return false;
          if (f.category && f.category !== "ALL" && r.productCategory !== f.category) return false;
          return true;
        }}
        exportFilename="PROVIO-suppliers.csv"
        onRowClick={(r) => setDetailTarget(r)}
      />

      <DetailDrawer
        open={!!detailTarget}
        onClose={() => setDetailTarget(null)}
        title={detailTarget?.name ?? ""}
        subtitle={detailTarget?.code ?? ""}
        badge={detailTarget && <EnterpriseStatusBadge status={detailTarget.status} />}
        footer={
          detailTarget &&
          canWrite && (
            <Link
              href={`/purchase/suppliers/${detailTarget.id}/edit`}
              className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC]"
            >
              <Edit3 className="h-4 w-4" />
              <span>Edit Supplier</span>
            </Link>
          )
        }
      >
        {detailTarget && (
          <div className="space-y-5">
            {(detailTarget.productName || detailTarget.productCategory || detailTarget.productLinks?.length > 0 || detailProductImages.length > 0) && (
              <div className="rounded-xl border border-[#E6ECF5] px-4 py-3 text-[13px]">
                <p className="text-[11px] font-bold tracking-wide text-[#475569] uppercase">Produk</p>
                {detailTarget.productName && <p className="mt-1 font-semibold text-[#0F172A]">{detailTarget.productName}</p>}
                {detailTarget.productCategory && (
                  <span className="mt-1 inline-block rounded-md bg-[#F1F5F9] px-2 py-0.5 text-[11.5px] font-semibold text-[#334155]">
                    {detailTarget.productCategory}
                  </span>
                )}
                {detailTarget.productLinks?.length > 0 && (
                  <ul className="mt-2 space-y-1">
                    {detailTarget.productLinks.map((l) => (
                      <li key={l}>
                        <a
                          href={l}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="inline-flex max-w-full items-center gap-1 text-[12.5px] text-[#007AFF] hover:underline"
                        >
                          <ExternalLink className="h-3.5 w-3.5 shrink-0" />
                          <span className="truncate">{l.replace(/^https?:\/\//, "")}</span>
                        </a>
                      </li>
                    ))}
                  </ul>
                )}
                {detailProductImages.length > 0 && (
                  <div className="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-4" aria-label={`Gambar produk ${detailTarget.name}`}>
                    {detailProductImages.map((link) => (
                      <div key={link.productImageUrl} className="min-w-0">
                        <div className="h-16 w-16 overflow-hidden rounded-lg border border-[#E2E8F0] bg-white">
                          {/* eslint-disable-next-line @next/next/no-img-element -- master SKU images may be hosted externally */}
                          <img
                            src={link.productImageUrl}
                            alt={link.productName || link.parentSku}
                            className="h-full w-full object-cover"
                          />
                        </div>
                        <p className="mt-1 truncate text-[10.5px] font-medium text-[#334155]" title={link.productName || link.parentSku}>
                          {link.productName || link.parentSku}
                        </p>
                        {link.productName && <p className="truncate font-mono text-[10px] text-[#64748B]">{link.parentSku}</p>}
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )}

            <div className="divide-y divide-[#F1F5F9] rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] px-4 text-[13px]">
              <div className="flex justify-between gap-3 py-2.5">
                <span className="text-[#64748B]">Contact Person</span>
                <span className="font-semibold text-[#0F172A]">{detailTarget.contactPerson || "—"}</span>
              </div>
              <div className="flex justify-between gap-3 py-2.5">
                <span className="text-[#64748B]">Telepon / WhatsApp</span>
                <span className="font-semibold text-[#0F172A]">{detailTarget.phone || "—"}</span>
              </div>
              <div className="flex justify-between gap-3 py-2.5">
                <span className="text-[#64748B]">Email</span>
                <span className="font-semibold text-[#007AFF]">{detailTarget.email || "—"}</span>
              </div>
              <div className="flex justify-between gap-3 py-2.5">
                <span className="text-[#64748B]">Website</span>
                {detailTarget.website ? (
                  <a href={detailTarget.website} target="_blank" rel="noopener noreferrer" className="truncate font-semibold text-[#007AFF] hover:underline">
                    {detailTarget.website.replace(/^https?:\/\//, "")}
                  </a>
                ) : (
                  <span className="font-semibold text-[#0F172A]">—</span>
                )}
              </div>
              <div className="py-2.5">
                <p className="text-[#64748B]">{t("Alamat", "Address")}</p>
                <p className="mt-0.5 font-medium text-[#0F172A]">{detailTarget.address || "—"}</p>
              </div>
              {detailTarget.notes && (
                <div className="py-2.5">
                  <p className="text-[#64748B]">{t("Catatan", "Notes")}</p>
                  <p className="mt-0.5 text-[#334155]">{detailTarget.notes}</p>
                </div>
              )}
            </div>

            <div>
              <p className="mb-2 text-[12px] font-bold tracking-wide text-[#475569] uppercase">
                {t("Riwayat Pembelian", "Purchase History")} ({supplierHistory.length} PO)
              </p>
              {supplierHistory.length === 0 ? (
                <p className="rounded-xl border border-dashed border-[#CBD5E1] p-4 text-center text-[12.5px] text-[#64748B]">
                  {t("Belum ada Purchase Order untuk supplier ini.", "No Purchase Orders for this supplier yet.")}
                </p>
              ) : (
                <div className="space-y-2">
                  {supplierHistory.map((po) => (
                    <Link
                      key={po.id}
                      href={`/purchase/orders/${po.id}`}
                      className="flex items-center justify-between rounded-xl border border-[#E6ECF5] px-3.5 py-2.5 hover:bg-[#F8FAFC]"
                    >
                      <div>
                        <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{po.poNumber}</p>
                        <p className="text-[11.5px] text-[#64748B]">
                          Order {po.orderDate} · {po.warehouseCode}
                        </p>
                      </div>
                      <div className="text-right">
                        <p className="text-[12.5px] font-bold text-[#0F172A]">{formatIDR(po.totalAmount)}</p>
                        <EnterpriseStatusBadge status={po.status} />
                      </div>
                    </Link>
                  ))}
                </div>
              )}
            </div>
          </div>
        )}
      </DetailDrawer>

      <ConfirmDialog
        open={!!deleteTarget}
        onClose={() => setDeleteTarget(null)}
        title={`Hapus ${deleteTarget?.name ?? ""}`}
        description="Supplier yang sudah dipakai di Purchase Order tidak bisa dihapus; ubah statusnya menjadi INACTIVE."
        confirmLabel="Hapus Supplier"
        tone="danger"
        onConfirm={() => {
          if (deleteTarget) void handleDelete(deleteTarget);
        }}
      />
    </div>
  );
}
