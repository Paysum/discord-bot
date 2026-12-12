create table public.discord_event_feeds (
 bot_id uuid primary key references public.discord_bots(id) on delete cascade,
 store_id uuid not null references public.stores(id) on delete cascade,
 guild_id text not null, channel_id text not null,
 mode text not null check(mode in ('orders','sales','all')),
 updated_at timestamptz not null default now()
);
create index discord_event_feed_store on public.discord_event_feeds(store_id);
create table public.discord_event_queue (
 id bigint generated always as identity primary key,
 bot_id uuid not null references public.discord_event_feeds(bot_id) on delete cascade,
 revision timestamptz not null, event_type text not null,
 message jsonb not null, attempts int not null default 0,
 due timestamptz not null default now(), created_at timestamptz not null default now()
);
create index discord_event_queue_due on public.discord_event_queue(bot_id,due);
alter table public.discord_event_feeds enable row level security;
alter table public.discord_event_queue enable row level security;
revoke all on public.discord_event_feeds,public.discord_event_queue from public,anon,authenticated;
grant select,insert,update,delete on public.discord_event_feeds,public.discord_event_queue to service_role;
grant usage on sequence public.discord_event_queue_id_seq to service_role;
