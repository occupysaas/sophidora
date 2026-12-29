-- Two lists of rights together, in the usual order.
CREATE FUNCTION all_rights(a text[], b text[]) RETURNS text[]
LANGUAGE sql IMMUTABLE AS $$
    SELECT array_agg(r ORDER BY n) FROM unnest(ARRAY['view', 'create', 'edit', 'delete', 'comment', 'administer']) WITH ORDINALITY AS known(r, n)
    WHERE r = ANY (a) OR r = ANY (b)
$$;
