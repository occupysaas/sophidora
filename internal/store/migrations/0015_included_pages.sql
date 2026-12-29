-- Pages that other pages include count as links now. Read those pages again.
WITH including AS (
    SELECT p.id FROM pages p JOIN page_versions v ON v.page_id = p.id AND v.number = p.version
    WHERE v.document::text ~ '"(include|excerpt-include|children)"'
), again AS (
    UPDATE page_links SET version = 0 WHERE page_id IN (SELECT id FROM including)
)
INSERT INTO search_waiting (page_id) SELECT id FROM including;
