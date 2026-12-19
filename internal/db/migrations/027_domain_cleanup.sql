-- The outbox survives cascading account deletion. Never remove customer files.
CREATE TABLE pending_domain_cleanup (
    domain_id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    name TEXT NOT NULL,
    kind TEXT NOT NULL
);
CREATE TRIGGER enqueue_domain_cleanup AFTER DELETE ON domains BEGIN
    INSERT INTO pending_domain_cleanup(domain_id,user_id,name,kind)
    VALUES(OLD.id, OLD.user_id, OLD.name, OLD.type);
END;
