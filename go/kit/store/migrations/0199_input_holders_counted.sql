-- additive
-- input_holders is counted in table_changes: the agent.detail watch reads who holds an agent's input (AgentDetail.input_holders).
INSERT INTO table_changes(name) VALUES('input_holders');
CREATE TRIGGER tc_input_holders_i AFTER INSERT ON input_holders
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'input_holders'; END;
CREATE TRIGGER tc_input_holders_u AFTER UPDATE ON input_holders
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'input_holders'; END;
CREATE TRIGGER tc_input_holders_d AFTER DELETE ON input_holders
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'input_holders'; END;
