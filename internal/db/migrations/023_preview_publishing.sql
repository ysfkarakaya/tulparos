-- 023_preview_publishing.sql
-- Domainless site preview & staging publishing support (Tier 1 wildcard preview + Tier 2 quick tunnel + domain swap)

ALTER TABLE domains ADD COLUMN is_preview INTEGER NOT NULL DEFAULT 0;
ALTER TABLE domains ADD COLUMN preview_slug TEXT NOT NULL DEFAULT '';
