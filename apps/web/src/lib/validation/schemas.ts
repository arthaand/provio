import { z } from "zod";

// Form schemas. Numeric inputs are registered with valueAsNumber (or setValueAs),
// so the schemas validate numbers directly and input type equals output type.

const UUID_RE = /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/;
const uuid = z.string().regex(UUID_RE, "Harus berupa UUID");
const qty = z.number({ error: "Harus berupa angka" }).int("Harus bilangan bulat").min(0, "Tidak boleh negatif");

export const loginSchema = z.object({
  email: z.string().trim().min(1, "Email atau username wajib diisi"),
  password: z.string().min(1, "Kata sandi wajib diisi"),
});
export type LoginInput = z.infer<typeof loginSchema>;

export const snapshotSchema = z.object({ physical: qty, reserved: qty, safety_stock: qty });
export type SnapshotInput = z.infer<typeof snapshotSchema>;

export const ruleSchema = z
  .object({
    integration_store_id: uuid,
    mode: z.enum(["FIXED", "PERCENT"]),
    value: qty,
    min: qty,
    max: qty.nullable(),
  })
  .refine((r) => r.mode !== "PERCENT" || r.value <= 100, { message: "Persentase maksimal 100", path: ["value"] })
  .refine((r) => r.max === null || r.max >= r.min, { message: "Maksimum harus ≥ minimum", path: ["max"] });

export const allocationSchema = z
  .object({ rules: z.array(ruleSchema).min(1, "Tambahkan minimal satu kanal") })
  .refine((v) => new Set(v.rules.map((r) => r.integration_store_id)).size === v.rules.length, {
    message: "Setiap kanal hanya boleh muncul sekali",
    path: ["rules"],
  })
  .refine((v) => v.rules.filter((r) => r.mode === "PERCENT").reduce((s, r) => s + r.value, 0) <= 100, {
    message: "Total persentase tidak boleh lebih dari 100",
    path: ["rules"],
  });
export type AllocationInput = z.infer<typeof allocationSchema>;

const positiveId = z.number({ error: "Harus berupa angka" }).int("Harus bilangan bulat").positive("Wajib diisi");

export const variantMappingSchema = z.object({
  shopee_item_id: positiveId,
  shopee_model_id: positiveId,
  shopee_sku: z.string().trim().max(100),
  loopa_merchant_id: z.string().trim().min(1, "Seller ID Loopa wajib"),
  loopa_store_id: z.string().trim().min(1, "Store ID Loopa wajib"),
  loopa_product_id: z.string().trim().min(1, "Product ID Loopa wajib"),
  loopa_variant_id: z.string().trim().min(1, "Variant ID Loopa wajib"),
  loopa_sku: z.string().trim().min(1, "SKU Loopa wajib").max(100),
});
export type VariantMappingInput = z.infer<typeof variantMappingSchema>;

export const CSV_COLUMNS = [
  "shopee_item_id",
  "shopee_model_id",
  "shopee_sku",
  "loopa_merchant_id",
  "loopa_store_id",
  "loopa_product_id",
  "loopa_variant_id",
  "loopa_sku",
] as const;

// parseMappingCSV parses pasted CSV lines in CSV_COLUMNS order and returns valid
// rows plus per-line errors. Callers must not submit when errors is non-empty.
export function parseMappingCSV(text: string) {
  const rows: VariantMappingInput[] = [];
  const errors: { line: number; message: string }[] = [];
  const lines = text.split(/\r?\n/).map((l) => l.trim()).filter(Boolean);
  lines.forEach((line, i) => {
    if (i === 0 && line.toLowerCase().startsWith("shopee_item_id")) return; // header row
    const cells = line.split(",").map((c) => c.trim());
    if (cells.length !== CSV_COLUMNS.length) {
      errors.push({ line: i + 1, message: `Harus ${CSV_COLUMNS.length} kolom, ditemukan ${cells.length}` });
      return;
    }
    const parsed = variantMappingSchema.safeParse({
      shopee_item_id: Number(cells[0]),
      shopee_model_id: Number(cells[1]),
      shopee_sku: cells[2],
      loopa_merchant_id: cells[3],
      loopa_store_id: cells[4],
      loopa_product_id: cells[5],
      loopa_variant_id: cells[6],
      loopa_sku: cells[7],
    });
    if (parsed.success) rows.push(parsed.data);
    else errors.push({ line: i + 1, message: parsed.error.issues.map((x) => x.message).join("; ") });
  });
  return { rows, errors };
}

export const syncRequestSchema = z.object({ sku: z.string().trim().min(1, "SKU wajib diisi").max(100) });
export type SyncRequestInput = z.infer<typeof syncRequestSchema>;

// numberOrNull is used as setValueAs for optional numeric inputs.
export const numberOrNull = (v: unknown) => (v === "" || v === null || v === undefined ? null : Number(v));
