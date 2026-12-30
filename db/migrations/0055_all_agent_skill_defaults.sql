-- Adopt the operator-requested all-skills default for existing installations.
-- This runs once; later explicit opt-outs remain intact across restarts.
UPDATE agent_skill_visibility SET enabled=true WHERE NOT enabled;
