ALTER TABLE convero.live_dollar_traces ADD COLUMN IF NOT EXISTS http_status UInt16 DEFAULT 0;
ALTER TABLE convero.live_dollar_traces ADD COLUMN IF NOT EXISTS emq Float64 DEFAULT 0;
