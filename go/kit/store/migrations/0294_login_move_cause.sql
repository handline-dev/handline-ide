-- 0293 named every owed move a person's. One with nobody behind it was the recovery off a blocked login.
UPDATE session_ends SET why='login', rev=rev+1 WHERE why='move' AND asked_by='daemon' AND step='starting' AND next_account != '';
