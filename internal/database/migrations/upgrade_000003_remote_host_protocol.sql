-- Protocol and device type are two different things: protocol is how the panel
-- talks to the host, device type is what the host is. Before this they were
-- folded into the host's tags and port, which is why the form showed a single
-- "Server Type & Protocol" selector.
ALTER TABLE remote_host_configs ADD COLUMN IF NOT EXISTS protocol VARCHAR(20) NOT NULL DEFAULT 'ssh';
ALTER TABLE remote_host_configs ADD COLUMN IF NOT EXISTS device_type VARCHAR(30) NOT NULL DEFAULT 'vm-linux';

-- Backfill from the old encoding.
UPDATE remote_host_configs SET protocol = 'rdp'
WHERE protocol = 'ssh' AND (port = 3389 OR 'rdp' = ANY(tags) OR lower(username) = 'administrator');
UPDATE remote_host_configs SET protocol = 'vnc'
WHERE protocol = 'ssh' AND (port = 5900 OR 'vnc' = ANY(tags));
UPDATE remote_host_configs SET protocol = 'telnet'
WHERE protocol = 'ssh' AND (port = 23 OR 'telnet' = ANY(tags));
UPDATE remote_host_configs SET device_type = 'vm-windows'
WHERE protocol = 'rdp' AND device_type = 'vm-linux';
