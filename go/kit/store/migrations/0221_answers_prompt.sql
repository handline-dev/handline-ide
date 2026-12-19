-- additive
-- requests.answers_prompt: for a person's chat message that answered the question its agent waited on, that prompt row (prompt_blocks.id);
-- NULL for any other message.
ALTER TABLE requests ADD COLUMN answers_prompt INTEGER;
