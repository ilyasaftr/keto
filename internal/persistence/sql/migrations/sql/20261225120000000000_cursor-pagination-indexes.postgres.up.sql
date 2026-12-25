-- Cursor pagination indexes for relation tuple listing.
--
-- Forward listing (no subject filter) orders by namespace, object,
-- relation, subject_id (NULLS FIRST, so subject-set tuples come before
-- subject-ID tuples within a group), subject_set_namespace,
-- subject_set_object, subject_set_relation, commit_time, shard_id.
-- One forward index in exactly that order serves unfiltered, namespace,
-- object and relation listings and namespace/object/relation lookups.
--
-- Subject-filtered listing orders by relation, namespace, object,
-- commit_time, shard_id after the subject equality. Two partial reverse
-- indexes serve subject-ID and subject-set subjects; a tuple is in
-- exactly one of them.
--
-- Together a tuple is in two secondary indexes (forward + one reverse),
-- down from three (full + one forward partial + one reverse partial) in
-- the five keto_relation_tuples_uuid_* indexes dropped below.
CREATE INDEX IF NOT EXISTS keto_relation_tuples_forward_idx ON keto_relation_tuples (nid, namespace, object, relation, subject_id ASC NULLS FIRST, subject_set_namespace ASC NULLS FIRST, subject_set_object ASC NULLS FIRST, subject_set_relation ASC NULLS FIRST, commit_time, shard_id);
CREATE INDEX IF NOT EXISTS keto_relation_tuples_reverse_ids_idx ON keto_relation_tuples (nid, subject_id, relation, namespace, object, commit_time, shard_id) WHERE subject_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS keto_relation_tuples_reverse_sets_idx ON keto_relation_tuples (nid, subject_set_namespace, subject_set_object, subject_set_relation, relation, namespace, object, commit_time, shard_id) WHERE subject_id IS NULL;
DROP INDEX IF EXISTS keto_relation_tuples_uuid_subject_ids_idx;
DROP INDEX IF EXISTS keto_relation_tuples_uuid_subject_sets_idx;
DROP INDEX IF EXISTS keto_relation_tuples_uuid_full_idx;
DROP INDEX IF EXISTS keto_relation_tuples_uuid_reverse_subject_ids_idx;
DROP INDEX IF EXISTS keto_relation_tuples_uuid_reverse_subject_sets_idx;
