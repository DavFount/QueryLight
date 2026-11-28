-- Safe to apply again to the disposable fixture. Keep existing sample edits.
BEGIN;
CREATE TABLE IF NOT EXISTS public.editable_samples (
    id bigint PRIMARY KEY,
    label varchar(48) NOT NULL UNIQUE,
    note text
);
INSERT INTO public.editable_samples VALUES (1, 'First editable row', NULL), (2, 'Second editable row', '')
ON CONFLICT (id) DO NOTHING;
GRANT SELECT, UPDATE (label, note) ON public.editable_samples TO querylight;

-- Live tests create unique, short-lived tables here. The role still has only
-- scoped SELECT/UPDATE rights on the shared editable sample.
CREATE SCHEMA IF NOT EXISTS editing_fixture AUTHORIZATION querylight;
COMMIT;
