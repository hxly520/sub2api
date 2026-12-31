-- Ordered per-key fallback groups for text-request resilience.
-- Existing keys default to no fallbacks and retain their current behavior.
ALTER TABLE api_keys
    ADD COLUMN IF NOT EXISTS fallback_group_ids JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE api_keys
    DROP CONSTRAINT IF EXISTS api_keys_fallback_group_ids_max_four;

ALTER TABLE api_keys
    ADD CONSTRAINT api_keys_fallback_group_ids_max_four
    CHECK (
        CASE
            WHEN jsonb_typeof(fallback_group_ids) = 'array'
                THEN jsonb_array_length(fallback_group_ids) <= 4
                    AND NOT jsonb_path_exists(
                        fallback_group_ids,
                        '$[*] ? (@.type() != "number" || @ <= 0 || @ != @.floor())'
                    )
            ELSE FALSE
        END
    );

COMMENT ON COLUMN api_keys.fallback_group_ids IS
    'Ordered API-key fallback group IDs for supported text requests; empty preserves legacy single-group routing';
