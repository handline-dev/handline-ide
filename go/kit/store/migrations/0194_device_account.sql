-- devices.account_device is the device's id at the account server, once the master registered it there: revoking the device removes it
-- there too. NULL for a device paired before its master signed in, which is registered on its next connection.
ALTER TABLE devices ADD COLUMN account_device TEXT;
