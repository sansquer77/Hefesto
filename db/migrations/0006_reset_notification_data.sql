-- Green-field reset for the notification subsystem. The removed transports and
-- their encrypted channel configurations are no longer part of this version;
-- notification events and delivery history are auxiliary notification data and
-- can be discarded without touching findings, evidence or tasks.
DELETE FROM notification_deliveries;
DELETE FROM notification_events;
DELETE FROM notification_channels;
