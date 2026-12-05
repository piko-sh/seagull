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

# JSON_QUERY may return NULL even over a non-null document when a path is absent or selects a scalar.
json_query(json json, path text) json called-on-null
json_exists(json json, path text) boolean
json_equals(json json, other json) boolean
json_detailed(json json) json
json_loose(json json) json
json_compact(json json) json
json_normalize(json json) json

# These JSON conversions can return NULL for an input of the wrong shape.
json_array_intersect(json json, other json) json called-on-null
json_key_value(json json, path text) json called-on-null
json_object_filter_keys(json json, other json) json called-on-null
json_object_to_array(json json) json called-on-null

# Oracle-compatible functions work in the default SQL mode.
nvl(value any, other any) any called-on-null
nvl2(value any, other any, fallback any) any called-on-null
decode_oracle(value any, other any, fallback any) any called-on-null variadic=3
concat_operator_oracle(value any) text called-on-null variadic=1
ltrim_oracle(string text) text called-on-null
rtrim_oracle(string text) text called-on-null
trim_oracle(string text) text called-on-null
lpad_oracle(string text, length int) text called-on-null
lpad_oracle(string text, length int, pad text) text called-on-null
rpad_oracle(string text, length int) text called-on-null
rpad_oracle(string text, length int, pad text) text called-on-null
replace_oracle(string text, from_string text, to_string text) text called-on-null
substr_oracle(string text, position int) text called-on-null
substr_oracle(string text, position int, length int) text called-on-null
add_months(date datetime, months int) datetime
to_char(value any) text
to_char(value any, format text) text
lengthb(string text) int
chr(code int) text

# Identifiers, checksums, text manipulation, key derivation and vector conversion.
sys_guid() varchar never-null
uuid_v4() text never-null
uuid_v7() text never-null
crc32(seed bigint, string text) int_unsigned
crc32c(string text) int_unsigned
crc32c(seed bigint, string text) int_unsigned
natural_sort_key(string text) text
sformat(format text, value any) text called-on-null variadic=1
kdf(key text, salt text, info text, kdf_name text, width int) varbinary min-arguments=2
vec_fromtext(string text) varbinary
vec_totext(vector varbinary) text
vec_distance_euclidean(vector varbinary, other varbinary) double
vec_distance_cosine(vector varbinary, other varbinary) double

# Percentiles take the value sorted by WITHIN GROUP as their second argument.
median(value any) double called-on-null window
percentile_cont(fraction double, value any) double called-on-null window
percentile_disc(fraction double, value any) any called-on-null window

# NEXTVAL advances the sequence. LASTVAL is NULL until the session reads it. SETVAL may leave the sequence unchanged.
nextval(sequence text) bigint never-null modifies-data
lastval(sequence text) bigint called-on-null
setval(sequence text, value bigint, is_used any, round bigint) bigint called-on-null modifies-data min-arguments=2

# These regular-expression and window functions replace their MySQL counterparts. LAST_VALUE also works without OVER.
regexp_instr(expression text, pattern text) int
regexp_substr(expression text, pattern text) text called-on-null
regexp_replace(expression text, pattern text, replacement text) text
lag(expression any, offset int) any called-on-null window min-arguments=1
lead(expression any, offset int) any called-on-null window min-arguments=1
last_value(expression any) any called-on-null return-type-from=1
