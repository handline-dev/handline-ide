-- simulator_runs: each Bash call an agent (its key) booted a simulator with in the last 7 days, by when it ended; it replaces heavy_runs,
-- whose other shapes and run times nothing reads.
CREATE TABLE simulator_runs (
  agent TEXT NOT NULL,
  ended INTEGER NOT NULL
);
CREATE INDEX simulator_runs_ended ON simulator_runs(ended);
INSERT INTO simulator_runs(agent, ended) SELECT agent, ended FROM heavy_runs WHERE shape = '@simulator';
DROP TABLE heavy_runs;
