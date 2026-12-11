-- 013_whole_unit_currencies.sql
-- Show amounts in whole units for currencies whose cents are not used in practice.
-- 002 added currencies.decimals with a default of 2, so databases whose currency rows
-- predate it kept 2 decimals for these currencies unless the seeder ran again. This
-- only changes how amounts are shown and entered; stored amounts are unchanged.

UPDATE currencies SET decimals = 0 WHERE code IN ('TWD', 'IDR', 'JPY', 'KRW') AND decimals <> 0;
