-- PostgreSQL / psql read-only audit. This is not a migration or a cleanup script.
-- For a non-default schema pass -v points_schema=SCHEMA through psql.
\set ON_ERROR_STOP on
\if :{?points_schema}
\else
\set points_schema points
\endif

BEGIN TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL search_path = pg_catalog;
SET LOCAL statement_timeout = '10s';
SET LOCAL lock_timeout = '1s';
SET LOCAL idle_in_transaction_session_timeout = '30s';

SELECT current_setting('transaction_read_only') AS transaction_read_only,
       NOT pg_is_in_recovery() AS is_primary;

-- Only object names, rounded statistics and storage sizes; no row payloads.
SELECT schemaname, relname, n_live_tup AS estimated_live_rows,
       pg_total_relation_size(relid) AS total_bytes
FROM pg_stat_user_tables
WHERE (schemaname = 'public' AND relname IN (
    'users', 'api_keys', 'groups', 'settings', 'usage_logs', 'audit_logs',
    'payment_orders', 'payment_audit_logs', 'payment_provider_instances',
    'usage_billing_dedup', 'usage_billing_dedup_archive', 'batch_image_jobs',
    'schema_migrations', 'atlas_schema_revisions', 'points_balance_credits',
    'media_generation_tasks', 'media_balance_holds',
    'link_card_group_authorizations', 'link_card_operations', 'link_card_ledger'
)) OR schemaname = :'points_schema'
ORDER BY schemaname, relname;

SELECT table_name, column_name, data_type
FROM information_schema.columns
WHERE table_schema = 'public' AND (
    (table_name = 'api_keys' AND (column_name = 'key_type' OR left(column_name, 5) = 'link_')) OR
    (table_name = 'media_balance_holds' AND column_name = 'funding_source') OR
    (table_name = 'users' AND column_name IN ('balance', 'frozen_balance')) OR
    (table_name = 'groups' AND column_name IN ('allow_image_generation', 'image_price_8k'))
)
ORDER BY table_name, column_name;

SELECT to_regclass('public.schema_migrations') IS NOT NULL AS migration_history_present,
       to_regclass('public.settings') IS NOT NULL AS settings_present,
       to_regclass('public.points_balance_credits') IS NOT NULL AS credits_present,
       to_regclass(format('%I.points_balance_grants', :'points_schema')) IS NOT NULL AS grants_present,
       to_regclass(format('%I.points_snapshot_refresh_runs', :'points_schema')) IS NOT NULL AS snapshots_present,
       to_regclass(format('%I.points_usage_history_backfill_jobs', :'points_schema')) IS NOT NULL AS backfill_present,
       to_regclass('public.media_generation_tasks') IS NOT NULL AS media_tasks_present,
       to_regclass('public.media_balance_holds') IS NOT NULL AS media_holds_present,
       to_regclass('public.link_card_ledger') IS NOT NULL AS link_ledger_present,
       EXISTS (SELECT FROM information_schema.columns WHERE table_schema = 'public'
           AND table_name = 'media_balance_holds' AND column_name = 'funding_source') AS funding_source_present,
       EXISTS (SELECT FROM information_schema.columns WHERE table_schema = 'public'
           AND table_name = 'api_keys' AND column_name = 'key_type') AS link_discriminator_present,
       EXISTS (SELECT FROM information_schema.columns WHERE table_schema = 'public'
           AND table_name = 'groups' AND column_name = 'allow_image_generation') AS image_group_gate_present
\gset

\if :migration_history_present
WITH expected(filename, expected_sha256) AS (VALUES
    ('173_media_generation_tasks.sql', '8a34f1f008e1e9850a0e21e2c1eb5387c8138cac14df37bbd8d011d709a5b5b5'),
    ('174_media_generation_task_public_ids.sql', '1abcf47ca45646b56031ccc01afc7ace0f5448f19d320fa2b977e914826e154b'),
    ('175_openai_first_response_settings.sql', 'a76cd8b55b950bd8d1e906fab22ba5cd54530d0bf200856af82b720f1be57911'),
    ('176_media_generation_finalization_recovery.sql', '81f37400638bdf3e1d2af534e1c12ccc2a4ff57f174cf5aab3a1048b2cc4e963'),
    ('177_media_generation_pricing_snapshot.sql', '0bdf7bea2aaeeed97cc6667cb65ef3f7246d50e79df12b2ce220cdf378b62a90'),
    ('178_media_balance_holds.sql', '8a6971e2bd98a897b60b625feb9405a78c2ac9008e0ec92a73c899dda7b8a996'),
    ('179_media_balance_hold_dispatch_state.sql', '5fca97b18550066dcf48565e3f6632e9d0d12d39d66285e6b2f99e3667b620e6'),
    ('192_media_balance_hold_reconciliation_index_notx.sql', '54f69ad18c66f4b99ce51d62702359358860e39f75b172d6066c47479977ebb8'),
    ('193_points_balance_credit_ledger.sql', '93e96042110a0189112d3ccda5bbf5d352eaa291eee7c5aec7eb3d418f903264'),
    ('194_link_cards.sql', '7a40799ddd3379acda1a3f704f110d81278a8d38705cd965325880996a8d23b4'),
    ('246_enable_gemini_image_generation_groups.sql', '87267be7ab657173768989e2b0b105c5569c5930a7f1ed124f4cf81e5198297c'),
    ('253_group_image_price_8k.sql', '374502b6fb23349053fa71cb9ee73f51c6ea3f9d1544df1344cf5e374398579c')
)
SELECT e.filename, m.applied_at,
       CASE WHEN m.filename IS NULL THEN 'absent'
            WHEN m.checksum = e.expected_sha256 THEN 'matches'
            ELSE 'differs' END AS migration_history
FROM expected e LEFT JOIN public.schema_migrations m ON m.filename = e.filename
ORDER BY e.filename;
\else
\echo schema_migrations is absent: an existing deployment cannot pass this check.
\endif

\if :settings_present
SELECT count(*) FILTER (WHERE left(key, 11) = 'link_cards_') AS retired_card_setting_rows,
       count(*) FILTER (WHERE key = 'link_cards_enabled' AND value = 'true') AS retired_card_enabled_flags,
       count(*) FILTER (WHERE left(key, 7) = 'points_') AS possible_retired_points_setting_rows,
       count(*) FILTER (WHERE key IN ('openai_first_response_enabled', 'openai_first_response_timeout_ms'))
           AS retired_first_response_setting_rows
FROM public.settings;
\endif

\if :image_group_gate_present
SELECT platform,
       count(*) FILTER (WHERE allow_image_generation IS TRUE) AS image_enabled,
       count(*) FILTER (WHERE allow_image_generation IS FALSE) AS image_disabled
FROM public.groups
WHERE platform IN ('gemini', 'antigravity', 'composite')
GROUP BY platform ORDER BY platform;
\endif

-- Cash links one way from the points service into public.users.balance. Count
-- applied receipts and unconfirmed outbox work; never print the source rows.
\if :credits_present
SELECT count(*) FILTER (WHERE kind = 'checkin' AND applied_at IS NOT NULL) AS applied_checkins,
       count(*) FILTER (WHERE kind = 'manual_grant' AND applied_at IS NOT NULL) AS applied_manual_grants,
       count(*) FILTER (WHERE kind = 'reversal' AND applied_at IS NOT NULL) AS applied_reversals,
       count(*) FILTER (WHERE applied_at IS NULL OR balance_after IS NULL) AS incomplete_receipts
FROM public.points_balance_credits;
\endif

\if :grants_present
SELECT count(*) AS all_points_grants,
       count(*) FILTER (WHERE status IN ('pending', 'processing', 'failed', 'reversal_pending', 'reversal_processing'))
           AS open_cash_work,
       count(*) FILTER (WHERE status IN ('permanently_failed', 'reversal_permanently_failed'))
           AS permanent_failures_to_review,
       count(*) FILTER (WHERE lease_until > now()) AS live_cash_leases,
       count(*) FILTER (WHERE status = 'settled') AS settled,
       count(*) FILTER (WHERE status = 'reversed') AS reversed
FROM :"points_schema".points_balance_grants;

\if :credits_present
WITH receipt_counts AS (
    SELECT g.id, g.status, g.settled_at,
        count(c.transaction_id) FILTER (WHERE c.kind = g.kind AND c.transaction_id = g.id
            AND c.user_id = g.user_id AND c.amount * 1000000 = g.amount_microusd
            AND c.applied_at IS NOT NULL AND c.balance_after IS NOT NULL) AS valid_credit,
        count(c.transaction_id) FILTER (WHERE c.kind = 'reversal' AND c.user_id = g.user_id
            AND c.amount * 1000000 = -g.amount_microusd
            AND c.applied_at IS NOT NULL AND c.balance_after IS NOT NULL) AS valid_debit,
        count(c.transaction_id) AS receipts
    FROM :"points_schema".points_balance_grants g
    LEFT JOIN public.points_balance_credits c ON c.source_reference = 'points-balance-grant:' || g.id::text
    GROUP BY g.id, g.status, g.settled_at
)
SELECT count(*) FILTER (WHERE (status = 'settled' OR settled_at IS NOT NULL) AND valid_credit <> 1)
           AS expected_credit_missing_or_invalid,
       count(*) FILTER (WHERE status = 'reversed' AND settled_at IS NOT NULL AND valid_debit <> 1)
           AS expected_reversal_missing_or_invalid,
       count(*) FILTER (WHERE status = 'reversed' AND settled_at IS NULL AND receipts <> 0)
           AS cancelled_before_credit_but_has_receipts,
       count(*) FILTER (WHERE status IN ('settled', 'reversed') AND receipts <> valid_credit + valid_debit)
           AS terminal_unmatched_receipts,
       count(*) FILTER (WHERE status = 'settled' AND valid_debit > 0) AS settled_but_has_debit
FROM receipt_counts;

SELECT count(*) AS bridge_receipts_without_source_grant
FROM public.points_balance_credits c
WHERE starts_with(c.source_reference, 'points-balance-grant:') AND NOT EXISTS (
    SELECT FROM :"points_schema".points_balance_grants g
    WHERE c.source_reference = 'points-balance-grant:' || g.id::text
);
\else
\echo points grant table exists without the bridge ledger: audit the schema/database placement before rollout.
\endif
\else
\echo No points grant table in the requested schema: verify deployment history and actual service schema before interpreting.
\endif

\if :snapshots_present
SELECT count(*) FILTER (WHERE status = 'running') AS points_snapshot_running
FROM :"points_schema".points_snapshot_refresh_runs;
\endif
\if :backfill_present
SELECT count(*) FILTER (WHERE status = 'running') AS points_backfill_running
FROM :"points_schema".points_usage_history_backfill_jobs;
\endif

-- The following entries are ledgers for removed products, not official batch-image jobs.
\if :media_tasks_present
SELECT count(*) AS historical_media_tasks,
       count(*) FILTER (WHERE status IN ('pending', 'running', 'processing')) AS historical_open_labels,
       count(*) FILTER (WHERE finalization_lease_until > now()) AS live_finalization_leases,
       count(*) FILTER (WHERE status IN ('succeeded', 'completed') AND usage_recorded_at IS NULL)
           AS successful_labels_without_recorded_usage
FROM public.media_generation_tasks;
\endif
\if :media_holds_present
SELECT count(*) AS historical_media_holds,
       count(*) FILTER (WHERE status IN ('reserved', 'dispatched', 'capture_pending')) AS active_or_expired_unsettled_holds,
       count(*) FILTER (WHERE settled_at IS NULL AND status NOT IN ('reserved', 'dispatched', 'capture_pending'))
           AS other_labels_without_settlement_time
FROM public.media_balance_holds;
\if :funding_source_present
SELECT count(*) FILTER (WHERE funding_source = 'link_card' AND status IN ('reserved', 'dispatched', 'capture_pending'))
           AS card_holds_unsettled,
       count(*) FILTER (WHERE funding_source = 'user_balance' AND status IN ('reserved', 'dispatched', 'capture_pending'))
           AS user_holds_unsettled
FROM public.media_balance_holds;
\endif
\endif

\if :link_discriminator_present
SELECT count(*) FILTER (WHERE key_type = 'link') AS historical_card_keys,
       count(*) FILTER (WHERE key_type = 'link' AND deleted_at IS NULL) AS card_keys_visible_to_official_repo_if_unguarded,
       count(*) FILTER (WHERE key_type = 'link' AND deleted_at IS NULL AND status = 'active') AS active_status_card_keys,
       count(*) FILTER (WHERE key_type = 'link' AND link_state IN ('active', 'pending_activation'))
           AS active_or_pending_card_states,
       count(*) FILTER (WHERE key_type = 'link' AND link_reserved_amount <> 0) AS keys_with_reserved_amount,
       count(*) FILTER (WHERE key_type = 'link' AND quota > quota_used) AS keys_with_remaining_quota,
       count(*) FILTER (WHERE key_type = 'link' AND quota < quota_used) AS keys_with_overage
FROM public.api_keys;
\else
\echo No legacy key discriminator visible: verify against migration history and role permissions.
\endif

\if :link_ledger_present
SELECT count(*) AS historical_card_ledger_entries,
       count(*) FILTER (WHERE entry_type = 'usage') AS historical_card_usage_entries,
       count(*) FILTER (WHERE entry_type = 'refund') AS historical_card_refund_entries
FROM public.link_card_ledger;
\endif

ROLLBACK;
