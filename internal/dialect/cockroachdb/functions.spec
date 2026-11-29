# Copyright 2026 PolitePixels Limited
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# This project stands against fascism, authoritarianism, and all forms of
# oppression. We built this to empower people, not to enable those who would
# strip others of their rights and dignity.

# Cluster identity, locality and timestamp functions.
unique_rowid() int8 never-null
cluster_logical_timestamp() numeric never-null
gateway_region() text never-null
rehome_row() text never-null
cluster_id() uuid schema=crdb_internal
node_id() int8 never-null schema=crdb_internal
locality_value(key text) text schema=crdb_internal
from_ip(value bytea) text
to_ip(address text) bytea
experimental_strftime(input timestamptz, format text) text
experimental_strptime(input text, format text) timestamptz

# Identifiers and follower reads.
gen_random_ulid() uuid never-null
unordered_unique_rowid() int8 never-null
uuid_v4() bytea never-null
uuid_generate_v4() uuid never-null
follower_read_timestamp() timestamptz never-null
ulid_to_uuid(value text) uuid
uuid_to_ulid(value uuid) text

# Fuzzy string matching and trigrams.
levenshtein(source text, target text) int8
levenshtein(source text, target text, ins_cost int8, del_cost int8, sub_cost int8) int8
soundex(source text) text
metaphone(source text, max_output_length int8) text
difference(source text, target text) int8
levenshtein_less_equal(source text, target text, max_d int8) int8
levenshtein_less_equal(source text, target text, ins_cost int8, del_cost int8, sub_cost int8, max_d int8) int8
dmetaphone(source text) text
dmetaphone_alt(source text) text
daitch_mokotoff(source text) text[] called-on-null
similarity(a text, b text) float8
show_trgm(input text) text[]

# Text, binary and full-text overloads.
btrim(value text) text
btrim(value text, characters text) text
ltrim(value text) text
ltrim(value text, characters text) text
rtrim(value text) text
rtrim(value text, characters text) text
overlay(value text, new_value text, start int8) text
overlay(value text, new_value text, start int8, count int8) text
to_tsvector(value text) tsvector
to_tsvector(config text, value text) tsvector
left(value bytea, n int8) bytea
right(value bytea, n int8) bytea
strpos(value bytea, substring bytea) int8

# Integer and floating-point logarithms and division.
ln(x int8) numeric
log10(x int8) numeric
log(x int8) numeric
log(base int8, x int8) numeric
log(base float8, x float8) float8
div(y int8, x int8) int8
div(y float8, x float8) float8

# The aggregate returns the type of its input array.
array_cat_agg(arrays any) any called-on-null aggregate return-type-from=1

# Session functions.
pg_sleep(seconds float8) bool

# Numeric overloads put FLOAT8 first where a placeholder can have several types.
abs(x float8) float8
abs(x int8) int8
abs(x numeric) numeric
sign(x float8) float8
sign(x int8) int8
sign(x numeric) numeric
mod(x float8, y float8) float8
mod(x int8, y int8) int8
mod(x numeric, y numeric) numeric
power(x float8, y float8) float8
power(x int8, y int8) int8
power(x numeric, y numeric) numeric
pow(x float8, y float8) float8
pow(x int8, y int8) int8
pow(x numeric, y numeric) numeric

# Bitwise aggregates preserve VARBIT and widen integers to INT8.
bit_and(x int8) int8 called-on-null aggregate
bit_and(x varbit) varbit called-on-null aggregate
bit_or(x int8) int8 called-on-null aggregate
bit_or(x varbit) varbit called-on-null aggregate
bit_xor(x int8) int8 called-on-null aggregate
bit_xor(x varbit) varbit called-on-null aggregate
sum(x float8) float8 called-on-null aggregate
sum(x int8) numeric called-on-null aggregate
sum(x numeric) numeric called-on-null aggregate
sum(x interval) interval called-on-null aggregate

# Integer rounding and bucket bounds.
ceil(x int8) float8
ceiling(x int8) float8
floor(x int8) float8
round(x float8, decimal_places int8) float8
random() float8 never-null
width_bucket(operand numeric, low numeric, high numeric, count int8) int8
width_bucket(operand int8, low int8, high int8, count int8) int8
