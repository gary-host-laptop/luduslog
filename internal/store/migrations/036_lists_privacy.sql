-- Unlisted lists are retired; keep them private rather than exposing them.
UPDATE lists SET privacy='private' WHERE privacy='unlisted';
