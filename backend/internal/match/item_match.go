package match

// itemHints maps words in the names of purchased items to a built-in category. The first word
// found wins, so the order matters: things named after food (咖啡機, 牛奶沐浴乳) come before food.
//
// Items count more than the user's own merchant rules, so only add words that are clear by
// themselves: 牛肉, not 牛, which is also in 牛仔褲.
var itemHints = []categoryHint{
	{category: "food", words: []string{"uber eats", "藥燉", "藥膳"}}, // not a ride, not medicine
	{category: "transport", words: []string{
		"汽油", "柴油", "無鉛", "加油", "機油", "洗車", "充電費", "停車", "車票", "高鐵", "台鐵", "捷運", "公車", "計程車",
		"悠遊卡", "一卡通", "uber", "taxi", "mrt", "parking", "bensin", "parkir",
	}},
	{category: "bills", words: []string{
		"電費", "水費", "瓦斯費", "天然氣", "電信費", "電話費", "月租費", "網路費", "收視費",
	}},
	{category: "entertainment", words: []string{
		"電影", "門票", "遊戲", "桌遊", "mycard", "movie",
	}},
	{category: "health", words: []string{
		"維他命", "維生素", "益生菌", "葉黃素", "魚油", "保健", "口罩", "藥", "繃帶", "ok繃", "體溫計", "快篩", "掛號",
		"vitamin", "pharmacy", "medicine", "obat",
	}},
	{category: "shopping", words: []string{
		// Personal care and household
		"衛生紙", "面紙", "紙巾", "衛生棉", "尿布", "沐浴", "洗髮", "潤髮", "洗面", "洗手", "洗衣", "洗碗", "牙膏", "牙刷",
		"乳液", "面膜", "化妝", "保養", "香水", "肥皂", "毛巾", "垃圾袋", "收納", "衣架", "燈泡", "清潔劑",
		"tissue", "shampoo", "soap", "tisu", "sabun",
		// Kitchen
		"咖啡機", "咖啡杯", "咖啡濾", "濾紙", "麵包機", "保溫", "水杯", "茶杯", "茶具", "茶壺", "馬克杯", "便當盒", "便當袋", "餐具", "保鮮",
		"湯匙", "筷子", "平底鍋", "湯鍋", "電鍋", "冰箱",
		// Pets
		"寵物", "貓砂", "貓糧", "狗糧", "罐罐",
		// Electronics
		"usb", "充電", "傳輸線", "延長線", "線材", "電池", "耳機", "手機", "滑鼠", "鍵盤", "cable", "charger", "battery",
		// Clothes
		"上衣", "t恤", "外套", "褲", "裙", "襪", "鞋", "內衣", "帽", "背包", "雨傘", "雨衣",
		// Stationery, books and toys
		"文具", "原子筆", "鉛筆", "筆記本", "膠帶", "影印", "列印", "書籍", "雜誌", "玩具",
	}},
	{category: "food", words: []string{
		// Drinks
		"咖啡", "拿鐵", "熱美式", "冰美式", "卡布奇諾", "摩卡", "奶茶", "珍奶", "奶綠", "紅茶", "綠茶", "青茶", "烏龍", "麥茶", "抹茶",
		"飲料", "果汁", "可樂", "汽水", "氣泡水", "礦泉水", "飲用水", "豆漿", "豆乳", "牛奶", "鮮奶", "鮮乳", "牛乳", "優酪乳", "優格",
		"啤酒", "紅酒", "可可",
		// Meals
		"早餐", "午餐", "晚餐", "宵夜", "便當", "飯糰", "炒飯", "肉飯", "雞飯", "燴飯", "丼", "咖哩", "麵", "粥", "水餃", "鍋貼", "包子", "饅頭", "小籠包", "壽司", "生魚片",
		"火鍋", "關東煮", "滷味", "沙拉", "三明治", "漢堡", "披薩", "比薩", "吐司", "貝果", "可頌", "薯條", "套餐",
		// Meat, eggs and seafood
		"雞胸", "雞腿", "雞排", "雞塊", "雞肉", "烤雞", "炸雞", "豬肉", "豬排", "牛肉", "牛排", "羊肉", "鮭魚", "鮪魚", "蝦仁", "海鮮",
		"香腸", "熱狗", "火腿", "培根", "貢丸", "豆腐", "豆干", "雞蛋", "茶葉蛋", "滷蛋",
		// Fruit, vegetables and staples
		"香蕉", "蘋果", "葡萄", "芭樂", "西瓜", "鳳梨", "草莓", "水果", "蔬菜", "時蔬", "高麗菜", "地瓜", "玉米", "白米", "醬油",
		// Snacks and desserts
		"餅", "蛋糕", "布丁", "豆花", "甜甜圈", "冰淇淋", "霜淇淋", "雪糕", "巧克力", "洋芋片", "糖果", "口香糖", "堅果",
		// English and Indonesian
		"coffee", "latte", "tea", "milk", "juice", "beer", "bento", "sandwich", "bread", "cake", "pizza", "burger", "rice", "noodle",
		"kopi", "teh", "susu", "nasi", "ayam", "mie", "roti",
	}},
}

// itemsCategory returns the built-in category most items belong to. On a tie the item listed
// first decides. It returns "" when no item is recognized.
func itemsCategory(items []string) string {
	votes := make(map[string]int)
	order := make([]string, 0, len(items))
	for _, item := range items {
		category := hintedCategory(item, itemHints)
		if category == "" {
			continue
		}
		if votes[category] == 0 {
			order = append(order, category)
		}
		votes[category]++
	}

	best := ""
	for _, category := range order {
		if votes[category] > votes[best] {
			best = category
		}
	}
	return best
}
