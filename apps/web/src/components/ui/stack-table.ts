"use client";

import { type RefObject, useEffect } from "react";

/**
 * Phones show every table inside a `.stack-table` element as one card per row
 * (see globals.css): the first cell is the card title and each other cell shows
 * its column name next to the value. This hook copies the column names from the
 * table header into each cell's data-label, and keeps them current as rows
 * change (paging, filters, sorting).
 */
export function useStackTableLabels(root: RefObject<HTMLElement | null>) {
  useEffect(() => {
    const el = root.current;
    if (!el) return;

    const label = () => {
      el.querySelectorAll<HTMLTableElement>(".stack-table table").forEach((table) => {
        const heads = Array.from(table.querySelectorAll<HTMLTableCellElement>("thead tr:last-child th"));
        const names: string[] = [];
        heads.forEach((th) => {
          const name = (th.textContent ?? "").replace(/\s+/g, " ").trim();
          for (let i = 0; i < Math.max(1, th.colSpan); i++) names.push(name);
        });
        table.querySelectorAll<HTMLTableRowElement>("tbody tr").forEach((tr) => {
          let col = 0;
          Array.from(tr.cells).forEach((td) => {
            const name = names[col] ?? "";
            if (td.getAttribute("data-label") !== name) td.setAttribute("data-label", name);
            col += Math.max(1, td.colSpan);
          });
        });
      });
    };

    label();
    const observer = new MutationObserver(label);
    observer.observe(el, { childList: true, subtree: true, characterData: true });
    return () => observer.disconnect();
  }, [root]);
}
