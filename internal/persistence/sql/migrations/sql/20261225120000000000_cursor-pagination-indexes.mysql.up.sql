-- Cursor pagination indexes for relation tuple listing. See the postgres
-- migration for the index rationale. MySQL has no partial indexes, so one
-- combined reverse index serves both subject forms: a subject-ID query
-- pins subject_id and the subject_set_* columns (IS NULL), a subject-set
-- query pins subject_id (IS NULL) and the subject_set_* columns, and both
-- then read relation, namespace, object, commit_time, shard_id in order.
-- Together with the forward index a tuple stays in two secondary
-- indexes, but both now carry the full listing order including the
-- shard_id tie-breaker.
CREATE INDEX keto_relation_tuples_forward_idx ON keto_relation_tuples (nid, namespace, object, relation, subject_id, subject_set_namespace, subject_set_object, subject_set_relation, commit_time, shard_id);
CREATE INDEX keto_relation_tuples_reverse_idx ON keto_relation_tuples (nid, subject_id, subject_set_namespace, subject_set_object, subject_set_relation, relation, namespace, object, commit_time, shard_id);
DROP INDEX keto_relation_tuples_uuid_full_idx ON keto_relation_tuples;
DROP INDEX keto_relation_tuples_uuid_reverse_subject_idx ON keto_relation_tuples;
