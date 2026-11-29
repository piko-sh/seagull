-- sgl.query(name: ReadEvents, command: many)
SELECT
    precise,
    toTime(happened) AS clock,
    clamp(small, wide, wide) AS clamped,
    assumeNotNull(maybe) AS assumed,
    geohashDecode(address) AS location,
    bech32Decode(address) AS decoded,
    toStartOfSecond(CAST(happened AS DateTime64)) AS second_start
FROM events;
