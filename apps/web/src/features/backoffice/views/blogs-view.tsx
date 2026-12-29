"use client";

import { useQueryClient } from "@tanstack/react-query";
import { Pencil, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Field, Input, Select, Textarea } from "@/components/ui/form";
import { ConfirmDialog, EnterpriseDataTable, EnterprisePageHeader, type TableColumn } from "@/components/enterprise/enterprise-ui";
import { formatDateTime } from "@/lib/utils/format";
import { bo, formatDate, type BlogPost } from "../api";
import { BoStatus, Modal, statusText, useBoList, useToast } from "../ui";

type Form = Pick<BlogPost, "title" | "slug" | "category" | "author" | "excerpt" | "content" | "status">;
const empty: Form = { title: "", slug: "", category: "", author: "", excerpt: "", content: "", status: "DRAFT" };

export function BlogsView() {
  const qc = useQueryClient();
  const toast = useToast();
  const posts = useBoList<BlogPost>(["blogs"], "/blogs");
  const [editing, setEditing] = useState<BlogPost | "new" | null>(null);
  const [form, setForm] = useState<Form>(empty);
  const [saving, setSaving] = useState(false);
  const [deleting, setDeleting] = useState<BlogPost | null>(null);

  function open(p: BlogPost | "new") {
    setEditing(p);
    setForm(p === "new" ? empty : { title: p.title, slug: p.slug, category: p.category, author: p.author, excerpt: p.excerpt, content: p.content, status: p.status });
  }

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    try {
      if (editing === "new") await bo("/blogs", { method: "POST", body: form });
      else if (editing) await bo(`/blogs/${editing.id}`, { method: "PUT", body: form });
      toast.success(form.status === "PUBLISHED" ? "Artikel diterbitkan." : "Artikel disimpan.");
      setEditing(null);
      qc.invalidateQueries({ queryKey: ["backoffice", "blogs"] });
    } catch (err) {
      toast.error(err);
    } finally {
      setSaving(false);
    }
  }

  async function remove(p: BlogPost) {
    try {
      await bo(`/blogs/${p.id}`, { method: "DELETE" });
      toast.success("Artikel dihapus.");
      qc.invalidateQueries({ queryKey: ["backoffice", "blogs"] });
    } catch (err) {
      toast.error(err);
    } finally {
      setDeleting(null);
    }
  }

  const categories = Array.from(new Set((posts.data ?? []).map((p) => p.category).filter(Boolean)));

  const columns: TableColumn<BlogPost>[] = [
    {
      key: "title",
      header: "Judul & Kategori",
      sortValue: (p) => p.title.toLowerCase(),
      csvValue: (p) => p.title,
      render: (p) => (
        <div className="max-w-[380px] whitespace-normal">
          <p className="font-semibold text-navy-900">{p.title}</p>
          <p className="text-[11.5px] text-navy-500">
            {p.category || "Tanpa kategori"} · /{p.slug}
          </p>
        </div>
      ),
    },
    { key: "author", header: "Penulis", sortValue: (p) => p.author, render: (p) => <span>{p.author || "—"}</span> },
    { key: "status", header: "Status", sortValue: (p) => p.status, csvValue: (p) => p.status, render: (p) => <BoStatus status={p.status} /> },
    { key: "published", header: "Terbit", sortValue: (p) => p.published_at ?? "", csvValue: (p) => p.published_at ?? "", render: (p) => <span className="text-[12px]">{formatDate(p.published_at)}</span> },
    { key: "updated", header: "Diubah", sortValue: (p) => p.updated_at, csvValue: (p) => p.updated_at, render: (p) => <span className="text-[12px]">{formatDateTime(p.updated_at)}</span> },
    {
      key: "actions",
      header: "Aksi",
      align: "right",
      render: (p) => (
        <div className="flex justify-end gap-1.5" onClick={(e) => e.stopPropagation()}>
          <Button size="sm" variant="outline" onClick={() => open(p)} aria-label={`Edit ${p.title}`}>
            <Pencil className="h-3.5 w-3.5" />
          </Button>
          <Button size="sm" variant="outline" className="text-red-600" onClick={() => setDeleting(p)} aria-label={`Hapus ${p.title}`}>
            <Trash2 className="h-3.5 w-3.5" />
          </Button>
        </div>
      ),
    },
  ];

  return (
    <div>
      <EnterprisePageHeader
        category="Konten"
        title="Blog & Artikel"
        description="Tulis dan kelola artikel edukasi serta panduan untuk merchant PROViO."
        actions={
          <Button onClick={() => open("new")}>
            <Plus className="h-4 w-4" /> Tulis Artikel
          </Button>
        }
      />
      <EnterpriseDataTable
        data={posts.data ?? []}
        columns={columns}
        getRowId={(p) => p.id}
        isLoading={posts.isLoading}
        error={posts.error}
        onRetry={() => posts.refetch()}
        onRowClick={open}
        searchPlaceholder="Cari judul, kategori, atau penulis…"
        searchMatcher={(p, q) => `${p.title} ${p.category} ${p.author} ${p.slug}`.toLowerCase().includes(q.toLowerCase())}
        filters={[
          { key: "status", label: "Status", options: ["DRAFT", "PUBLISHED", "ARCHIVED"].map((s) => ({ value: s, label: statusText(s) })) },
          ...(categories.length ? [{ key: "cat", label: "Kategori", options: categories.map((c) => ({ value: c, label: c })) }] : []),
        ]}
        filterMatcher={(p, f) => (!f.status || p.status === f.status) && (!f.cat || p.category === f.cat)}
        exportFilename="provio-blog.csv"
        emptyTitle="Belum ada artikel"
      />

      <Modal
        open={editing !== null}
        onClose={() => setEditing(null)}
        title={editing === "new" ? "Tulis Artikel Baru" : "Edit Artikel"}
        wide
        footer={
          <>
            <Button variant="outline" onClick={() => setEditing(null)}>
              Batal
            </Button>
            <Button type="submit" form="blog-form" loading={saving}>
              {form.status === "PUBLISHED" ? "Simpan & terbitkan" : "Simpan"}
            </Button>
          </>
        }
      >
        <form id="blog-form" onSubmit={save} className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div className="sm:col-span-2">
            <Field label="Judul" htmlFor="b-title">
              <Input id="b-title" required maxLength={200} value={form.title} onChange={(e) => setForm({ ...form, title: e.target.value })} />
            </Field>
          </div>
          <Field label="Slug URL" htmlFor="b-slug" hint="Kosongkan untuk dibuat otomatis dari judul">
            <Input id="b-slug" value={form.slug} onChange={(e) => setForm({ ...form, slug: e.target.value })} placeholder="cara-sinkron-stok-shopee" />
          </Field>
          <Field label="Kategori" htmlFor="b-cat">
            <Input id="b-cat" list="b-cat-list" value={form.category} onChange={(e) => setForm({ ...form, category: e.target.value })} placeholder="Panduan" />
            <datalist id="b-cat-list">
              {categories.map((c) => (
                <option key={c} value={c} />
              ))}
            </datalist>
          </Field>
          <Field label="Penulis" htmlFor="b-author" hint="Kosongkan untuk memakai nama Anda">
            <Input id="b-author" value={form.author} onChange={(e) => setForm({ ...form, author: e.target.value })} />
          </Field>
          <Field label="Status" htmlFor="b-status">
            <Select id="b-status" value={form.status} onChange={(e) => setForm({ ...form, status: e.target.value as Form["status"] })}>
              <option value="DRAFT">Draft</option>
              <option value="PUBLISHED">Terbitkan</option>
              <option value="ARCHIVED">Arsip</option>
            </Select>
          </Field>
          <div className="sm:col-span-2">
            <Field label="Ringkasan" htmlFor="b-ex">
              <Textarea id="b-ex" rows={2} value={form.excerpt} onChange={(e) => setForm({ ...form, excerpt: e.target.value })} />
            </Field>
          </div>
          <div className="sm:col-span-2">
            <Field label="Konten" htmlFor="b-content" hint="Mendukung Markdown">
              <Textarea id="b-content" rows={12} className="font-mono text-[13px]" value={form.content} onChange={(e) => setForm({ ...form, content: e.target.value })} />
            </Field>
          </div>
        </form>
      </Modal>

      <ConfirmDialog
        open={!!deleting}
        onClose={() => setDeleting(null)}
        onConfirm={() => deleting && remove(deleting)}
        title="Hapus artikel?"
        description={deleting ? `"${deleting.title}" akan dihapus permanen.` : ""}
        confirmLabel="Hapus"
        tone="danger"
      />
    </div>
  );
}
