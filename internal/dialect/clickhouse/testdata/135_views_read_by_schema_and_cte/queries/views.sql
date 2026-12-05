-- sgl.query(name: OtherItems, command: many)
SELECT id, label FROM other_items;

-- sgl.query(name: NamedLikeGoods, command: many)
SELECT id, label FROM named_like_goods;

-- sgl.query(name: NestedLikeGoods, command: many)
SELECT id, label FROM nested_like_goods;

-- sgl.query(name: MainGoods, command: many)
SELECT id, label FROM main_goods;

-- sgl.query(name: StockView, command: many)
SELECT id, label FROM stock_view;
