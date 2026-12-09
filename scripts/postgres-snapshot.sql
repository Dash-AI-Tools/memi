-- Run with psql -XAt -v ON_ERROR_STOP=1. Contains secrets: protect the output.
-- JSONB orders object keys; C collation gives stable ordering across servers.
SET timezone = 'UTC';
SELECT format(
  'SELECT %L || ''|'' || count(*) || ''|'' || coalesce(jsonb_agg(to_jsonb(t) ORDER BY to_jsonb(t)::text COLLATE "C"), ''[]''::jsonb)::text FROM public.%I t;',
  tablename, tablename)
FROM pg_tables WHERE schemaname = 'public' ORDER BY tablename COLLATE "C"
\gexec
SELECT 'attachment-digests|' || id || '|' || md5(content) FROM attachments ORDER BY id;
