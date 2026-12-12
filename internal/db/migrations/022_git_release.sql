CREATE TABLE git_releases (
  domain_id TEXT PRIMARY KEY REFERENCES domains(id) ON DELETE CASCADE,
  deploy_id TEXT NOT NULL REFERENCES git_deploys(id) ON DELETE CASCADE,
  previous_dir TEXT NOT NULL,
  previous_hash TEXT NOT NULL,
  current_hash TEXT NOT NULL,
  previous_commit TEXT NOT NULL,
  version TEXT NOT NULL
);
