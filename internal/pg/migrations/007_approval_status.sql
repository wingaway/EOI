-- Approval queue lifecycle: pending -> approved | rejected.
ALTER TABLE eoi_core.approval_record
  ADD COLUMN IF NOT EXISTS status text NOT NULL DEFAULT 'pending';

UPDATE eoi_core.approval_record
  SET status = 'approved'
  WHERE approved = true AND status = 'pending';
