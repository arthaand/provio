-- Satu entri ledger hanya boleh dibalik satu kali.
CREATE UNIQUE INDEX inventory_ledger_reversal_uq ON inventory_ledger (reverses_entry_id)
    WHERE reverses_entry_id IS NOT NULL;
