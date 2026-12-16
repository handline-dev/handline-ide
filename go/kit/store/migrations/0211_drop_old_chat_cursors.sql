-- The cursors of the chat events that chat.line took the place of; nothing reads them.
DELETE FROM cursors WHERE name IN ('stream:chat_touched', 'stream:chat_events', 'stream:chat_prompts', 'stream:chat_sessions');
