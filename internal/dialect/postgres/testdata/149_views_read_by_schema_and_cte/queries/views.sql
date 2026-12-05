-- sgl.query(name: OtherItems, command: many)
SELECT id, label FROM other_items;

-- sgl.query(name: NamedLikeItems, command: many)
SELECT id, label FROM named_like_items;

-- sgl.query(name: NestedLikeItems, command: many)
SELECT id, label FROM nested_like_items;
