-- Disposable local fixture. The application connects as a non-superuser.
CREATE ROLE querylight LOGIN PASSWORD 'querylight-local-only';

CREATE TABLE public.fixture_ready (id integer PRIMARY KEY);
INSERT INTO public.fixture_ready VALUES (1);

CREATE TABLE public.grid_rows (
    id integer PRIMARY KEY,
    label text NOT NULL
);
INSERT INTO public.grid_rows
SELECT id, 'Synthetic row ' || id FROM generate_series(1, 650) AS id;

CREATE TABLE public.value_samples (
    id integer PRIMARY KEY,
    nullable_text text,
    empty_text text NOT NULL,
    big_value bigint NOT NULL,
    exact_value numeric(30, 8) NOT NULL,
    recorded_at timestamp(6) NOT NULL,
    timezone_sample timestamptz NOT NULL,
    json_document json NOT NULL,
    jsonb_document jsonb NOT NULL,
    bytes bytea NOT NULL,
    uuid_value uuid NOT NULL,
    flags integer[] NOT NULL,
    enabled boolean NOT NULL
);
INSERT INTO public.value_samples VALUES (
    1, NULL, '', 9223372036854775807, 1234567890123456789012.12340000,
    '2026-10-15 12:34:56.123456', '2026-10-15 12:34:56.123456+02',
    '{"as_text": "9223372036854775807", "unicode": "雪"}',
    '{"string": "hello", "count": 1}', decode('0001fffe4142', 'hex'),
    '10000000-0000-4000-8000-000000000001', ARRAY[1, 2, NULL], true
);

CREATE TABLE public.large_cells (id integer PRIMARY KEY, payload text);
INSERT INTO public.large_cells VALUES (1, repeat('x', 300000));
CREATE TABLE public.empty_table (id integer PRIMARY KEY);
CREATE VIEW public.ready_view AS SELECT id FROM public.fixture_ready;

CREATE SCHEMA "Odd Schema";
CREATE TABLE "Odd Schema"."odd""table" (id integer PRIMARY KEY, label text);
INSERT INTO "Odd Schema"."odd""table" VALUES (2, 'Second'), (1, 'First');

CREATE SCHEMA private_fixture;
CREATE TABLE private_fixture.hidden (id integer);

GRANT USAGE ON SCHEMA public, "Odd Schema" TO querylight;
GRANT SELECT ON ALL TABLES IN SCHEMA public, "Odd Schema" TO querylight;
