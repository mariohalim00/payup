DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM members m
        WHERE NOT EXISTS (
            SELECT 1 FROM group_members gm WHERE gm.member_id = m.id
        )
    ) THEN
        RAISE EXCEPTION 'cannot migrate member records without a group membership';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM groups g
        WHERE NOT EXISTS (
            SELECT 1
            FROM group_members gm
            WHERE gm.group_id = g.id AND gm.member_id = g.owner_id
        )
    ) THEN
        RAISE EXCEPTION 'cannot migrate a group without its owner membership';
    END IF;

    IF EXISTS (
        SELECT 1 FROM (
            SELECT e.group_id, e.created_by AS member_id FROM expenses e
            UNION ALL SELECT e.group_id, ep.member_id FROM expense_payers ep JOIN expenses e ON e.id = ep.expense_id
            UNION ALL SELECT e.group_id, es.member_id FROM expense_shares es JOIN expenses e ON e.id = es.expense_id
            UNION ALL SELECT group_id, from_member_id FROM settlements
            UNION ALL SELECT group_id, to_member_id FROM settlements
            UNION ALL SELECT group_id, created_by FROM settlements
            UNION ALL SELECT group_id, created_by FROM group_invites
            UNION ALL SELECT group_id, placeholder_member_id FROM group_invites WHERE placeholder_member_id IS NOT NULL
            UNION ALL SELECT group_id, uploaded_by FROM receipt_drafts
        ) refs
        WHERE refs.member_id IS NOT NULL AND NOT EXISTS (
            SELECT 1 FROM group_members gm
            WHERE gm.group_id = refs.group_id AND gm.member_id = refs.member_id
        )
    ) THEN
        RAISE EXCEPTION 'cannot migrate: a record references a member that has no group_members row in that record''s group';
    END IF;
END;
$$;

ALTER TABLE members ADD COLUMN group_id TEXT REFERENCES groups(id) ON DELETE CASCADE;
ALTER TABLE members ADD COLUMN role TEXT NOT NULL DEFAULT 'member';
ALTER TABLE members ADD COLUMN active BOOLEAN NOT NULL DEFAULT TRUE;

CREATE TEMP TABLE member_group_remap ON COMMIT DROP AS
SELECT
    member_id AS old_id,
    group_id,
    CASE WHEN gm.member_id = g.owner_id THEN 'owner' WHEN gm.role = 'owner' THEN 'member' ELSE gm.role END AS role,
    active,
    CASE
        WHEN ROW_NUMBER() OVER (PARTITION BY member_id ORDER BY group_id) = 1 THEN member_id
        ELSE 'member-' || gen_random_uuid()::TEXT
    END AS new_id
FROM group_members gm
JOIN groups g ON g.id = gm.group_id;

UPDATE members m
SET group_id = remap.group_id, role = remap.role, active = remap.active
FROM member_group_remap remap
WHERE m.id = remap.old_id AND remap.new_id = remap.old_id;

INSERT INTO members(id, name, created_at, account_id, group_id, role, active)
SELECT remap.new_id, m.name, m.created_at, m.account_id, remap.group_id, remap.role, remap.active
FROM members m
JOIN member_group_remap remap ON remap.old_id = m.id
WHERE remap.new_id <> remap.old_id;

UPDATE expenses e
SET created_by = remap.new_id
FROM member_group_remap remap
WHERE e.group_id = remap.group_id AND e.created_by = remap.old_id;

UPDATE expense_payers ep
SET member_id = remap.new_id
FROM expenses e, member_group_remap remap
WHERE e.id = ep.expense_id
  AND e.group_id = remap.group_id
  AND ep.member_id = remap.old_id;

UPDATE expense_shares es
SET member_id = remap.new_id
FROM expenses e, member_group_remap remap
WHERE e.id = es.expense_id
  AND e.group_id = remap.group_id
  AND es.member_id = remap.old_id;

UPDATE settlements s
SET from_member_id = remap.new_id
FROM member_group_remap remap
WHERE s.group_id = remap.group_id AND s.from_member_id = remap.old_id;

UPDATE settlements s
SET to_member_id = remap.new_id
FROM member_group_remap remap
WHERE s.group_id = remap.group_id AND s.to_member_id = remap.old_id;

UPDATE settlements s
SET created_by = remap.new_id
FROM member_group_remap remap
WHERE s.group_id = remap.group_id AND s.created_by = remap.old_id;

UPDATE group_invites gi
SET created_by = remap.new_id
FROM member_group_remap remap
WHERE gi.group_id = remap.group_id AND gi.created_by = remap.old_id;

UPDATE group_invites gi
SET placeholder_member_id = remap.new_id
FROM member_group_remap remap
WHERE gi.group_id = remap.group_id AND gi.placeholder_member_id = remap.old_id;

UPDATE receipt_drafts rd
SET uploaded_by = remap.new_id
FROM member_group_remap remap
WHERE rd.group_id = remap.group_id AND rd.uploaded_by = remap.old_id;

ALTER TABLE members ALTER COLUMN group_id SET NOT NULL;
ALTER TABLE groups DROP COLUMN owner_id;
DROP TABLE group_members;

CREATE INDEX members_group_active_idx ON members(group_id, active);
CREATE UNIQUE INDEX members_group_account_unique_idx ON members(group_id, account_id)
    WHERE active AND account_id IS NOT NULL;
CREATE UNIQUE INDEX members_group_owner_unique_idx ON members(group_id)
    WHERE role = 'owner';
