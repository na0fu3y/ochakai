-- Verifying is its own grant (decision 0177).
--
-- Writing was verifying: whoever could edit a concept could also stand
-- behind it, so an organization in which many people write and a few
-- answer for what is written had no way to say so. may_verify is the
-- power between the two, and it carries the two acts that take a verified
-- concept away from where it was verified, deleting it and moving it.
--
-- Every rule that could write could verify until now, so every such rule
-- goes on verifying: nobody loses anything by upgrading, a delegated
-- confirmation job included, and an administrator narrows from there.
-- The column itself defaults to false, because every rule written after
-- this one says which it is.
ALTER TABLE access_rule ADD COLUMN IF NOT EXISTS may_verify boolean NOT NULL DEFAULT false;
UPDATE access_rule SET may_verify = may_write;
