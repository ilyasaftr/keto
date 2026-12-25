-- Recreate the previous indexes before dropping the cursor pagination
-- indexes: MySQL needs an index starting with nid for the nid foreign
-- key, and dropping both new indexes first leaves none.
CREATE INDEX keto_relation_tuples_uuid_full_idx ON keto_relation_tuples (nid, namespace, object, relation, subject_id, subject_set_namespace, subject_set_object, subject_set_relation, commit_time);
CREATE INDEX keto_relation_tuples_uuid_reverse_subject_idx ON keto_relation_tuples (nid, subject_id, subject_set_namespace, subject_set_object, subject_set_relation, relation, namespace);
DROP INDEX keto_relation_tuples_forward_idx ON keto_relation_tuples;
DROP INDEX keto_relation_tuples_reverse_idx ON keto_relation_tuples;
