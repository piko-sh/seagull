CREATE TABLE items (
    id BIGINT NOT NULL,
    grp BIGINT NOT NULL,
    score BIGINT,
    PRIMARY KEY (id),
    KEY idx_grp (grp)
) PARTITION BY HASH (id) PARTITIONS 2;
