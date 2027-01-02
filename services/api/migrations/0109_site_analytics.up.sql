-- Visitor analytics of the public website (backoffice "Analytics Pengunjung").
-- One row per page view. No cookie and no raw IP: visitor_hash is a daily hash
-- of IP + user agent with a server secret, so a visitor is counted once per day
-- and cannot be followed across days. bot is the crawler name ('' = a person).
CREATE TABLE IF NOT EXISTS backoffice.site_pageviews (
    id            bigserial    PRIMARY KEY,
    viewed_at     timestamptz  NOT NULL DEFAULT now(),
    path          varchar(300) NOT NULL,
    referrer_host varchar(200) NOT NULL DEFAULT '',
    utm_source    varchar(100) NOT NULL DEFAULT '',
    utm_medium    varchar(100) NOT NULL DEFAULT '',
    utm_campaign  varchar(100) NOT NULL DEFAULT '',
    visitor_hash  varchar(32)  NOT NULL DEFAULT '',
    device        varchar(16)  NOT NULL DEFAULT '',
    browser       varchar(32)  NOT NULL DEFAULT '',
    lang          varchar(8)   NOT NULL DEFAULT '',
    bot           varchar(40)  NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS site_pageviews_viewed_idx ON backoffice.site_pageviews (viewed_at);
CREATE INDEX IF NOT EXISTS site_pageviews_bot_idx ON backoffice.site_pageviews (bot, viewed_at) WHERE bot <> '';
