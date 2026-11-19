create table note (id bigserial primary key, owner_id text not null, title varchar(200) not null);
create index note_owner_idx on note (owner_id);
