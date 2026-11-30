-- Synthetic clinic source database for the EOI pilot connector.
-- This is a real PostgreSQL schema with a read-only role, not a fixture file.
-- All patient identifiers are synthetic.

DROP SCHEMA IF EXISTS clinic_raw CASCADE;
CREATE SCHEMA clinic_raw;

CREATE TABLE clinic_raw.visits (
  visit_id text PRIMARY KEY,
  patient_id text NOT NULL,
  clinic_id text NOT NULL,
  appointment_at timestamptz NOT NULL,
  treatment text NOT NULL,
  amount numeric(12,2) NOT NULL,
  status text NOT NULL
);

INSERT INTO clinic_raw.visits (visit_id, patient_id, clinic_id, appointment_at, treatment, amount, status) VALUES
('V-1001', 'P-0001', 'GZ-01', '2026-11-20 09:00:00+08', 'Supragingival scaling', 380.00, 'completed'),
('V-1002', 'P-0002', 'GZ-01', '2026-11-20 10:30:00+08', 'Caries filling', 680.00, 'completed'),
('V-1003', 'P-0003', 'GZ-02', '2026-11-20 14:00:00+08', 'Orthodontic follow-up', 1200.00, 'completed'),
('V-1004', 'P-0004', 'GZ-01', '2026-11-21 09:30:00+08', 'Implant review', 900.00, 'completed'),
('V-1005', 'P-0005', 'GZ-02', '2026-11-21 11:00:00+08', 'Root canal treatment', 1600.00, 'completed'),
('V-1006', 'P-0006', 'GZ-01', '2026-11-22 09:00:00+08', 'Pediatric fluoride', 260.00, 'completed'),
('V-1007', 'P-0007', 'GZ-02', '2026-11-22 15:30:00+08', 'Aesthetic restoration', 3200.00, 'completed'),
('V-1008', 'P-0008', 'GZ-01', '2026-11-23 10:00:00+08', 'Periodontal review', 480.00, 'completed'),
('V-1009', 'P-0009', 'GZ-02', '2026-11-23 16:00:00+08', 'Extraction', 520.00, 'completed'),
('V-1010', 'P-0010', 'GZ-01', '2026-11-24 09:30:00+08', 'Orthodontic consultation', 800.00, 'completed'),
('V-1011', 'P-0011', 'GZ-01', '2026-11-24 14:30:00+08', 'Follow-up', 0.00, 'no_show'),
('V-1012', 'P-0012', 'GZ-02', '2026-11-25 09:00:00+08', 'Implant review', 900.00, 'confirmed'),
('V-1013', 'P-0013', 'GZ-01', '2026-11-25 11:30:00+08', 'Cleaning', 380.00, 'confirmed'),
('V-1014', 'P-0014', 'GZ-02', '2026-11-26 10:00:00+08', 'Orthodontic follow-up', 1200.00, 'confirmed'),
('V-1015', 'P-0015', 'GZ-01', '2026-11-26 15:00:00+08', 'Filling', 680.00, 'scheduled'),
('V-1016', 'P-0016', 'GZ-02', '2026-11-27 09:30:00+08', 'Root canal treatment', 1600.00, 'scheduled'),
('V-1017', 'P-0017', 'GZ-01', '2026-11-27 14:00:00+08', 'Follow-up', 0.00, 'no_show'),
('V-1018', 'P-0018', 'GZ-02', '2026-11-28 10:30:00+08', 'Aesthetic restoration', 3200.00, 'confirmed'),
('V-1019', 'P-0019', 'GZ-01', '2026-11-28 16:00:00+08', 'Pediatric fluoride', 260.00, 'scheduled'),
('V-1020', 'P-0020', 'GZ-02', '2026-11-29 09:00:00+08', 'Periodontal review', 480.00, 'scheduled');

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'clinic_reader') THEN
    CREATE ROLE clinic_reader LOGIN PASSWORD 'clinic_reader';
  ELSE
    ALTER ROLE clinic_reader WITH LOGIN PASSWORD 'clinic_reader';
  END IF;
END $$;

REVOKE ALL ON SCHEMA clinic_raw FROM clinic_reader;
GRANT USAGE ON SCHEMA clinic_raw TO clinic_reader;
GRANT SELECT ON clinic_raw.visits TO clinic_reader;
