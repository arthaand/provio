"use client";

import { api } from "@/lib/api/client";
import { paymentTermShort, type PurchaseOrder, type PurchaseOrderLine, type Supplier } from "@/features/purchase/api";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { formatNumber } from "@/lib/utils/format";

const PO_STATUS_LABELS: Record<PurchaseOrder["status"], string> = {
  DRAFT: "Draft",
  PENDING_APPROVAL: "Menunggu Approval",
  APPROVED: "Approved",
  ORDERED: "Ordered (Dikirim)",
  PARTIALLY_RECEIVED: "Diterima Sebagian",
  COMPLETED: "Selesai",
  CANCELLED: "Dibatalkan",
};

const PO_STATUS_COLORS: Record<PurchaseOrder["status"], { bg: [number, number, number]; fg: [number, number, number] }> = {
  DRAFT: { bg: [241, 245, 249], fg: [71, 85, 105] },
  PENDING_APPROVAL: { bg: [254, 243, 199], fg: [180, 83, 9] },
  APPROVED: { bg: [219, 234, 254], fg: [29, 78, 216] },
  ORDERED: { bg: [224, 242, 254], fg: [3, 105, 161] },
  PARTIALLY_RECEIVED: { bg: [254, 243, 199], fg: [180, 83, 9] },
  COMPLETED: { bg: [220, 252, 231], fg: [21, 128, 61] },
  CANCELLED: { bg: [254, 226, 226], fg: [185, 28, 28] },
};

function sanitizeFilename(s: string): string {
  return s.replace(/[^a-zA-Z0-9._-]+/g, "-").replace(/^-+|-+$/g, "") || "purchase-order";
}

function normalizeHttpUrl(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return "";
  return /^https?:\/\//i.test(trimmed) ? trimmed : `https://${trimmed}`;
}

/**
 * Resolves supplier product URLs for a PO line:
 * 1. Backend-resolved `line.productLinks` (works even without `catalog:read` permission).
 * 2. Exact `parentSku` (or `sku`) match in `supplier.productLinkDetails`.
 * 3. Unmapped (`parentSku === ""`) supplier product links or `supplier.productLinks` / `supplier.website`.
 */
export function resolvePOItemProductLinks(line: PurchaseOrderLine, supplier?: Supplier | null): string[] {
  const fromLine = (line.productLinks ?? []).map(normalizeHttpUrl).filter(Boolean);
  if (fromLine.length > 0) {
    return Array.from(new Set(fromLine));
  }
  if (!supplier) return [];

  const details = supplier.productLinkDetails ?? [];
  const parentKey = line.parentSku?.trim().toLowerCase() || "";
  const skuKey = line.sku.trim().toLowerCase();

  const exactMatches = details
    .filter((d) => {
      const k = d.parentSku?.trim().toLowerCase() || "";
      if (!k || !d.url?.trim()) return false;
      return (parentKey && k === parentKey) || k === skuKey || skuKey.startsWith(`${k}-`);
    })
    .map((d) => normalizeHttpUrl(d.url))
    .filter(Boolean);

  if (exactMatches.length > 0) {
    return Array.from(new Set(exactMatches));
  }

  const unmappedDetails = details
    .filter((d) => !d.parentSku?.trim() && d.url?.trim())
    .map((d) => normalizeHttpUrl(d.url))
    .filter(Boolean);
  if (unmappedDetails.length > 0) {
    return Array.from(new Set(unmappedDetails));
  }

  if (details.length === 0 && (supplier.productLinks?.length ?? 0) > 0) {
    return Array.from(new Set(supplier.productLinks.map(normalizeHttpUrl).filter(Boolean)));
  }

  if (supplier.website?.trim()) {
    return [normalizeHttpUrl(supplier.website)];
  }

  return [];
}

function loadPDFImage(url?: string): Promise<string | null> {
  if (!url) return Promise.resolve(null);
  return new Promise((resolve) => {
    const image = new Image();
    image.crossOrigin = "anonymous";
    image.onload = () => {
      try {
        const canvas = document.createElement("canvas");
        canvas.width = image.naturalWidth;
        canvas.height = image.naturalHeight;
        const ctx = canvas.getContext("2d");
        if (!ctx) return resolve(null);
        ctx.fillStyle = "#FFFFFF";
        ctx.fillRect(0, 0, canvas.width, canvas.height);
        ctx.drawImage(image, 0, 0);
        resolve(canvas.toDataURL("image/jpeg", 0.85));
      } catch {
        resolve(null);
      }
    };
    image.onerror = () => resolve(null);
    image.src = url;
  });
}

type POProductGroup = {
  groupKey: string;
  parentSku: string;
  productName: string;
  links: string[];
  items: PurchaseOrderLine[];
};

export async function downloadPurchaseOrderPDF(po: PurchaseOrder, supplier?: Supplier | null): Promise<void> {
  // Fetch fresh supplier details on demand when not yet cached so product links are guaranteed up to date
  let resolvedSupplier = supplier ?? null;
  if (!resolvedSupplier && po.supplierId) {
    try {
      resolvedSupplier = await api<Supplier>(`/purchase/suppliers/${encodeURIComponent(po.supplierId)}`);
    } catch {
      resolvedSupplier = null;
    }
  }

  const [{ default: jsPDF }, { default: autoTable }, loadedImages] = await Promise.all([
    import("jspdf"),
    import("jspdf-autotable"),
    Promise.all(po.items.map((it) => loadPDFImage(it.imageUrl))),
  ]);

  const imageByLineId = new Map<string, string | null>(
    po.items.map((it, idx) => [it.id, loadedImages[idx]]),
  );

  // Group items by Parent SKU (SKU Induk), preserving order
  const groupsMap = new Map<string, POProductGroup>();
  for (const it of po.items) {
    const rawParent = it.parentSku?.trim() || "";
    const groupKey = rawParent ? `parent:${rawParent.toLowerCase()}` : `name:${(it.productName || it.sku).trim().toLowerCase()}`;
    let group = groupsMap.get(groupKey);
    if (!group) {
      group = {
        groupKey,
        parentSku: rawParent || it.sku,
        productName: it.productName || "—",
        links: [],
        items: [],
      };
      groupsMap.set(groupKey, group);
    }
    group.items.push(it);
    if (!group.productName || group.productName === "—") {
      group.productName = it.productName || "—";
    }
    for (const url of resolvePOItemProductLinks(it, resolvedSupplier)) {
      if (!group.links.includes(url)) {
        group.links.push(url);
      }
    }
  }
  const productGroups = Array.from(groupsMap.values());

  const doc = new jsPDF({ orientation: "portrait", unit: "mm", format: "a4" });
  const pageWidth = doc.internal.pageSize.getWidth();
  const pageHeight = doc.internal.pageSize.getHeight();
  const margin = 12;
  const bottomMargin = 15;
  const contentWidth = pageWidth - margin * 2;
  const lastTableY = (fallback: number) =>
    (doc as typeof doc & { lastAutoTable?: { finalY: number } }).lastAutoTable?.finalY ?? fallback;

  // Top Header Band
  doc.setFillColor(15, 23, 42);
  doc.rect(0, 0, pageWidth, 29, "F");

  doc.setFont("helvetica", "bold");
  doc.setFontSize(17);
  doc.setTextColor(255, 255, 255);
  doc.text("PURCHASE ORDER", margin, 13);

  doc.setFont("helvetica", "normal");
  doc.setFontSize(8.5);
  doc.setTextColor(186, 200, 224);
  doc.text("PROViO Procurement & Inventory Management", margin, 19);
  doc.text(`Dicetak: ${new Date().toLocaleString("id-ID")}`, margin, 24);

  // PO Number & Status Badge on Right
  doc.setFont("helvetica", "bold");
  doc.setFontSize(12);
  doc.setTextColor(255, 255, 255);
  doc.text(po.poNumber, pageWidth - margin, 12, { align: "right" });

  const statusStyle = PO_STATUS_COLORS[po.status] ?? PO_STATUS_COLORS.DRAFT;
  const statusLabel = PO_STATUS_LABELS[po.status] ?? po.status;
  doc.setFontSize(8);
  const badgeW = doc.getTextWidth(statusLabel) + 7;
  const badgeX = pageWidth - margin - badgeW;
  doc.setFillColor(...statusStyle.bg);
  doc.roundedRect(badgeX, 15.5, badgeW, 6, 1.5, 1.5, "F");
  doc.setTextColor(...statusStyle.fg);
  doc.text(statusLabel, badgeX + badgeW / 2, 19.6, { align: "center" });

  let y = 35;

  // Supplier & PO Destination / Metadata 2-Column Summary
  const storeText = po.storeId ? `${po.storeCode} — ${po.storeName}` : "Semua Store (Umum)";
  const supplierLines = [
    resolvedSupplier?.code ? `${po.supplierName} (${resolvedSupplier.code})` : po.supplierName,
    resolvedSupplier?.contactPerson ? `Kontak: ${resolvedSupplier.contactPerson}` : "",
    [resolvedSupplier?.phone, resolvedSupplier?.email].filter(Boolean).join(" · "),
    resolvedSupplier?.address || "",
    resolvedSupplier?.website ? `Website: ${resolvedSupplier.website}` : "",
    resolvedSupplier?.paymentTerms ? `Termin Pembayaran: ${paymentTermShort(resolvedSupplier.paymentTerms)}` : "",
  ].filter(Boolean);

  const metaLines = [
    `Tanggal Order: ${po.orderDate || "—"}`,
    `Estimasi Tiba: ${po.expectedDeliveryDate || "—"}`,
    `Peruntukan Store: ${storeText}`,
    `Gudang Tujuan: ${po.warehouseCode || "—"}`,
    po.orderReference ? `Referensi Order: ${po.orderReference}` : "",
    po.createdByName ? `Dibuat oleh: ${po.createdByName}` : "",
    po.approvedByName ? `Disetujui oleh: ${po.approvedByName}` : "",
  ].filter(Boolean);

  autoTable(doc, {
    startY: y,
    columns: [
      { header: "SUPPLIER", dataKey: "supplier" },
      { header: "DETAIL PURCHASE ORDER", dataKey: "details" },
    ],
    body: [
      {
        supplier: supplierLines.join("\n") || "—",
        details: metaLines.join("\n") || "—",
      },
    ],
    theme: "grid",
    headStyles: {
      fillColor: [241, 245, 249],
      textColor: [51, 65, 85],
      fontSize: 8,
      fontStyle: "bold",
      cellPadding: { top: 2.2, right: 3, bottom: 2.2, left: 3 },
    },
    bodyStyles: {
      fillColor: [255, 255, 255],
      textColor: [15, 23, 42],
      fontSize: 8.2,
      cellPadding: 3,
      lineColor: [226, 232, 240],
      lineWidth: 0.2,
    },
    columnStyles: {
      supplier: { cellWidth: contentWidth * 0.48 },
      details: { cellWidth: contentWidth * 0.52 },
    },
    margin: { left: margin, right: margin },
  });

  y = lastTableY(y) + 6;

  // Daftar Produk Header (Grouped by SKU Induk, Nama Produk, dan Link Produk)
  const totalOrdered = po.items.reduce((s, i) => s + i.orderedQty, 0);
  const totalAccepted = po.items.reduce((s, i) => s + i.acceptedQty, 0);
  const hasReceivings = po.items.some((i) => i.acceptedQty > 0 || i.damagedQty > 0 || i.rejectedQty > 0);

  doc.setFont("helvetica", "bold");
  doc.setFontSize(9.5);
  doc.setTextColor(15, 23, 42);
  doc.text(
    `Daftar Produk (${productGroups.length} Produk Induk · ${po.items.length} SKU Variasi · ${formatNumber(totalOrdered)} unit dipesan${hasReceivings ? ` · ${formatNumber(totalAccepted)} diterima` : ""})`,
    margin,
    y,
  );
  y += 3;

  const thumbSize = 11.5; // mm square thumbnail on the left of SKU
  const thumbLeftPad = 2;
  const skuTextLeftPad = thumbLeftPad + thumbSize + 2.5;

  const variantColumns = [
    { header: "No", dataKey: "no" },
    { header: "Gambar & SKU", dataKey: "sku" },
    { header: "Variasi", dataKey: "variant" },
    { header: "Qty", dataKey: "ordered" },
    ...(hasReceivings
      ? [
          { header: "Terima", dataKey: "accepted" },
          { header: "Sisa", dataKey: "outstanding" },
        ]
      : []),
    { header: "Harga Satuan", dataKey: "unitCost" },
    { header: "Subtotal", dataKey: "lineTotal" },
  ];

  for (let gIdx = 0; gIdx < productGroups.length; gIdx++) {
    const group = productGroups[gIdx];
    if (y + 38 > pageHeight - bottomMargin) {
      doc.addPage();
      y = 15;
    }

    // 1. Group Header Table: SKU Induk | Nama Produk | Link Produk
    const primaryLink = group.links[0] || "";
    const linkText = group.links.length > 0 ? group.links.join("\n") : "Belum ada link produk";

    autoTable(doc, {
      startY: y,
      columns: [
        { header: "SKU Induk", dataKey: "parentSku" },
        { header: "Nama Produk", dataKey: "productName" },
        { header: "Link Produk", dataKey: "productLink" },
      ],
      body: [
        {
          parentSku: group.parentSku,
          productName: group.productName,
          productLink: linkText,
        },
      ],
      theme: "grid",
      headStyles: {
        fillColor: [0, 122, 255],
        textColor: [255, 255, 255],
        fontSize: 7.8,
        fontStyle: "bold",
        cellPadding: { top: 2, right: 2.5, bottom: 2, left: 2.5 },
      },
      bodyStyles: {
        fillColor: [239, 246, 255],
        textColor: [15, 23, 42],
        fontSize: 7.8,
        cellPadding: 2.5,
        lineColor: [191, 219, 254],
        lineWidth: 0.2,
        overflow: "linebreak",
      },
      columnStyles: {
        parentSku: { cellWidth: 34, font: "courier", fontStyle: "bold" },
        productName: { cellWidth: 74, fontStyle: "bold" },
        productLink: {
          cellWidth: contentWidth - 108,
          textColor: group.links.length > 0 ? [0, 102, 204] : [148, 163, 184],
        },
      },
      didDrawCell: (data) => {
        if (data.section === "body" && data.column.dataKey === "productLink" && primaryLink) {
          doc.link(data.cell.x, data.cell.y, data.cell.width, data.cell.height, { url: primaryLink });
        }
      },
      margin: { left: margin, right: margin, bottom: bottomMargin },
    });

    y = lastTableY(y) + 1.5;

    // 2. Variant Rows Table for this Parent SKU Group (Gambar Produk on the LEFT of SKU)
    const variantRows = group.items.map((it, idx) => ({
      no: String(idx + 1),
      sku: it.sku,
      variant: it.variantName?.trim() || "Default",
      ordered: formatNumber(it.orderedQty),
      accepted: formatNumber(it.acceptedQty),
      outstanding: formatNumber(it.outstandingQty),
      unitCost: formatIDR(it.unitCost),
      lineTotal: formatIDR(it.lineTotal),
    }));

    const groupOrderedQty = group.items.reduce((s, i) => s + i.orderedQty, 0);
    const groupSubtotal = group.items.reduce((s, i) => s + i.lineTotal, 0);

    autoTable(doc, {
      startY: y,
      columns: variantColumns,
      body: variantRows,
      ...(group.items.length > 1
        ? {
            foot: [
              {
                no: "",
                sku: `Subtotal ${group.parentSku} (${group.items.length} variasi)`,
                variant: "",
                ordered: formatNumber(groupOrderedQty),
                ...(hasReceivings ? { accepted: "", outstanding: "" } : {}),
                unitCost: "",
                lineTotal: formatIDR(groupSubtotal),
              },
            ],
          }
        : {}),
      theme: "grid",
      headStyles: {
        fillColor: [226, 232, 240],
        textColor: [30, 41, 59],
        fontSize: 7.5,
        fontStyle: "bold",
        cellPadding: 2,
      },
      bodyStyles: {
        textColor: [15, 23, 42],
        fontSize: 7.6,
        cellPadding: 2.2,
        minCellHeight: thumbSize + 3.4,
        valign: "middle",
        lineColor: [226, 232, 240],
        lineWidth: 0.2,
        overflow: "linebreak",
      },
      footStyles: {
        fillColor: [248, 250, 252],
        textColor: [15, 23, 42],
        fontSize: 7.6,
        fontStyle: "bold",
        cellPadding: 2.2,
        lineColor: [203, 213, 225],
        lineWidth: 0.2,
      },
      alternateRowStyles: {
        fillColor: [248, 250, 252],
      },
      columnStyles: {
        no: { cellWidth: 8, halign: "center" },
        sku: {
          cellWidth: 58,
          font: "courier",
          fontStyle: "bold",
          cellPadding: { top: 2.2, right: 2.5, bottom: 2.2, left: skuTextLeftPad },
        },
        ordered: { cellWidth: 15, halign: "right" },
        ...(hasReceivings
          ? {
              accepted: { cellWidth: 15, halign: "right" },
              outstanding: { cellWidth: 14, halign: "right" },
            }
          : {}),
        unitCost: { cellWidth: 25, halign: "right" },
        lineTotal: { cellWidth: 28, halign: "right", fontStyle: "bold" },
      },
      didParseCell: (data) => {
        if (data.section === "foot" && data.column.dataKey === "sku") {
          data.cell.styles.font = "helvetica";
          data.cell.styles.cellPadding = 2.2;
        }
        if (data.section === "foot" && (data.column.dataKey === "ordered" || data.column.dataKey === "lineTotal")) {
          data.cell.styles.halign = "right";
        }
      },
      didDrawCell: (data) => {
        if (data.section === "body" && data.column.dataKey === "sku") {
          const item = group.items[data.row.index];
          const img = item ? imageByLineId.get(item.id) : null;
          const imgX = data.cell.x + thumbLeftPad;
          const imgY = data.cell.y + (data.cell.height - thumbSize) / 2;
          if (img) {
            doc.addImage(img, "JPEG", imgX, imgY, thumbSize, thumbSize);
            doc.setDrawColor(226, 232, 240);
            doc.setLineWidth(0.2);
            doc.rect(imgX, imgY, thumbSize, thumbSize, "S");
          } else {
            doc.setFillColor(241, 245, 249);
            doc.setDrawColor(203, 213, 225);
            doc.setLineWidth(0.2);
            doc.roundedRect(imgX, imgY, thumbSize, thumbSize, 1, 1, "FD");
            doc.setFont("helvetica", "normal");
            doc.setFontSize(5.5);
            doc.setTextColor(148, 163, 184);
            doc.text("NO IMG", imgX + thumbSize / 2, imgY + thumbSize / 2 + 0.8, { align: "center" });
          }
        }
      },
      margin: { left: margin, right: margin, bottom: bottomMargin },
    });

    y = lastTableY(y) + 5.5;
  }

  // Additional Costs Table (when present)
  if ((po.additionalCosts?.length ?? 0) > 0) {
    if (y + 28 > pageHeight - bottomMargin) {
      doc.addPage();
      y = 16;
    }
    doc.setFont("helvetica", "bold");
    doc.setFontSize(9);
    doc.setTextColor(15, 23, 42);
    doc.text(`Biaya Tambahan (${po.additionalCosts.length})`, margin, y);
    y += 2.5;

    autoTable(doc, {
      startY: y,
      columns: [
        { header: "Jenis Biaya", dataKey: "type" },
        { header: "Deskripsi / Vendor", dataKey: "desc" },
        { header: "Tanggal", dataKey: "date" },
        { header: "Nominal", dataKey: "amount" },
      ],
      body: po.additionalCosts.map((c) => ({
        type: c.costTypeLabel || c.costType,
        desc: [c.description, c.vendor, c.reference ? `Ref: ${c.reference}` : ""].filter(Boolean).join(" · ") || "—",
        date: c.costDate || "—",
        amount: formatIDR(c.amount),
      })),
      theme: "grid",
      headStyles: {
        fillColor: [241, 245, 249],
        textColor: [51, 65, 85],
        fontSize: 7.5,
        fontStyle: "bold",
      },
      bodyStyles: {
        fontSize: 7.8,
        textColor: [30, 41, 59],
        cellPadding: 2.2,
      },
      columnStyles: {
        date: { cellWidth: 24 },
        amount: { cellWidth: 32, halign: "right", fontStyle: "bold" },
      },
      margin: { left: margin, right: margin, bottom: bottomMargin },
    });

    y = lastTableY(y) + 5;
  }

  // Cost Summary & Notes Block
  if (y + 42 > pageHeight - bottomMargin) {
    doc.addPage();
    y = 16;
  }

  const summaryRows: Array<{ label: string; value: string; bold?: boolean }> = [
    { label: "Subtotal Produk", value: formatIDR(po.subtotal) },
    ...(po.discountAmount > 0 ? [{ label: "Diskon", value: `- ${formatIDR(po.discountAmount)}` }] : []),
    ...(po.taxAmount > 0 || po.taxPct > 0 ? [{ label: `PPN (${po.taxPct}%)`, value: formatIDR(po.taxAmount) }] : []),
    ...(po.shippingCost > 0 ? [{ label: "Ongkos Kirim", value: formatIDR(po.shippingCost) }] : []),
    { label: "Total PO", value: formatIDR(po.totalAmount), bold: true },
    ...((po.additionalCostTotal ?? 0) > 0
      ? [
          { label: `Biaya Tambahan (${po.additionalCosts.length})`, value: `+ ${formatIDR(po.additionalCostTotal)}` },
          { label: "Total + Biaya Tambahan", value: formatIDR(po.landedTotal), bold: true },
        ]
      : []),
  ];

  // Notes on Left (if any)
  if (po.notes || po.attachmentName) {
    const notesWidth = contentWidth * 0.5;
    doc.setFont("helvetica", "bold");
    doc.setFontSize(8.5);
    doc.setTextColor(51, 65, 85);
    doc.text("Catatan", margin, y + 3);

    doc.setFont("helvetica", "normal");
    doc.setFontSize(8);
    doc.setTextColor(71, 85, 105);
    const noteContent = [
      po.notes,
      po.attachmentName ? `Lampiran: ${po.attachmentName}` : "",
    ]
      .filter(Boolean)
      .join("\n");
    const wrapped = doc.splitTextToSize(noteContent, notesWidth - 4);
    doc.text(wrapped, margin, y + 8);
  }

  // Summary Table on Right
  const summaryWidth = 78;
  autoTable(doc, {
    startY: y,
    columns: [
      { header: "Ringkasan", dataKey: "label" },
      { header: "Nilai", dataKey: "value" },
    ],
    showHead: "never",
    body: summaryRows.map((r) => ({ label: r.label, value: r.value })),
    theme: "grid",
    bodyStyles: {
      fontSize: 8.3,
      textColor: [15, 23, 42],
      cellPadding: 2.3,
      lineColor: [226, 232, 240],
      lineWidth: 0.2,
    },
    columnStyles: {
      label: { cellWidth: summaryWidth * 0.55, textColor: [71, 85, 105] },
      value: { cellWidth: summaryWidth * 0.45, halign: "right" },
    },
    didParseCell: (data) => {
      if (data.section === "body" && summaryRows[data.row.index]?.bold) {
        data.cell.styles.fontStyle = "bold";
        data.cell.styles.fillColor = [241, 245, 249];
        data.cell.styles.textColor = [15, 23, 42];
      }
    },
    margin: { left: pageWidth - margin - summaryWidth, right: margin, bottom: bottomMargin },
  });

  // Page numbering footer
  const totalPages = doc.getNumberOfPages?.() ?? doc.internal.pages.length - 1;
  for (let i = 1; i <= totalPages; i++) {
    doc.setPage(i);
    doc.setFont("helvetica", "normal");
    doc.setFontSize(7.5);
    doc.setTextColor(148, 163, 184);
    doc.text(
      `${po.poNumber} · ${po.supplierName} · Halaman ${i} dari ${totalPages}`,
      pageWidth / 2,
      pageHeight - 8,
      { align: "center" },
    );
  }

  doc.save(`${sanitizeFilename(po.poNumber)}.pdf`);
}
