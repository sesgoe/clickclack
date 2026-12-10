ALTER TABLE user_notification_settings
  ADD COLUMN default_channel_preference TEXT NOT NULL DEFAULT 'all'
  CHECK (default_channel_preference IN ('all', 'mentions', 'muted'));
