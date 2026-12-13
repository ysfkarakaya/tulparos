-- One counter per mailbox and minute. No subjects, bodies, recipients or passwords.
CREATE TABLE IF NOT EXISTS webmail_attempts (
    mailbox_id TEXT NOT NULL REFERENCES mailboxes(id) ON DELETE CASCADE,
    minute INTEGER NOT NULL,
    attempts INTEGER NOT NULL,
    PRIMARY KEY (mailbox_id, minute)
);
