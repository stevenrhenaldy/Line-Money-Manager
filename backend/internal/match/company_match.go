package match

import (
	"strings"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
)

// companyHints is checked from top to bottom and the first word found wins, so put names that
// would mislead the general words above them. Write 台, not 臺, and lowercase Latin letters.
//
// The words were checked against sellers in the Ministry of Finance's e-invoice prize lists:
// https://www.etax.nat.gov.tw/etw-main/ETW183W3_11303/ (one list per two months, 107/01 to 114/11).
var companyHints = []categoryHint{
	// Companies whose registered name hides, or contradicts, what they sell.
	{category: "shopping", words: []string{
		"蝦皮", "富邦媒體", "網路家庭", "創業家兄弟", "雅虎", "好市多", "酷澎", "全聯", "家福股份", "三商家購",
		"遠百企業", "大潤發", "大買家", "統一生活事業", "寶雅", "屈臣氏", "宜家家居", "特力屋", "優衣庫", "燦坤", "順發電腦", "迪卡儂",
		"潤泰創新", "喜互惠",
		"統一超商", "萊爾富", "來來超商", // convenience stores
	}},
	{category: "food", words: []string{
		"和德昌",         // McDonald's
		"悠旅生活",        // Starbucks
		"富胖達", "優食台灣", // foodpanda, Uber Eats
		"台灣善商", // Sukiya
		"uber portier", "爭鮮", "新東陽", "義美", "里仁", "鬍鬚張", "春水堂", "茶湯會", "茶之魔手", "大苑子", "六角國際",
	}},
	{category: "transport", words: []string{
		"統一精工", "山隆通運", "車容坊", // gas stations
		"普客二四", "中興電工", "日月亭", // car parks
		"睿能數位", // Gogoro
		"台灣大車隊",
	}},
	{category: "bills", words: []string{"台灣大哥大", "新世紀資通"}},
	{category: "entertainment", words: []string{"google asia", "apple distribution", "valve corporation", "netflix", "spotify"}},
	{category: "", words: []string{"汽車旅館"}}, // a motel, not a car business; no built-in category fits

	// General words for the kind of business.
	{category: "food", words: []string{
		"餐飲", "餐廳", "餐館", "餐旅", "餐酒", "早餐", "餐店", "食堂", "小館", "小吃", "美食", "料理", "廚房", "便當", "食品", "麵館", "麵店",
		"拉麵", "麵線", "鍋物", "火鍋", "鍋貼", "水餃", "燒肉", "燒烤", "牛排", "牛肉麵", "雞排", "壽司", "漢堡", "豆漿", "滷味", "豆花",
		"咖啡", "綠茶", "茶飲", "茶行", "茶坊", "冷飲", "飲料", "飲品", "冰店", "冰品", "烘焙", "麵包", "蛋糕", "餅店", "甜點",
		"水果",
	}},
	{category: "transport", words: []string{
		"加油站", "中油", "石油", "台塑石化", "停車", "鐵路", "捷運", "客運", "計程車", "租車", "航空", "汽車", "機車", "輪胎",
	}},
	{category: "bills", words: []string{
		"電信", "台灣電力", "自來水", "瓦斯", "天然氣", "煤氣", "有線電視", "寬頻",
	}},
	{category: "health", words: []string{
		"醫院", "醫療", "診所", "牙醫", "中醫", "藥局", "藥師", "藥行", "藥房", "藥業", "藥品", "藥妝", "藥粧", "眼鏡", "健身",
	}},
	{category: "entertainment", words: []string{
		"影城", "影院", "戲院", "電影", "ktv", "歡唱", "娛樂", "遊樂", "遊戲", "樂園", "電競",
	}},
	{category: "shopping", words: []string{
		"便利商店", "便利超商", "百貨", "購物", "超市", "超級市場", "量販", "賣場", "生活館", "五金", "服飾", "鞋業", "家具", "傢俱", "家電", "電器",
		"用品店", "書店", "書局", "圖書", "文具", "博客來", "誠品",
	}},
}

// companyCategory guesses the built-in category name from a company name such as
// "鼎王餐飲股份有限公司". It returns "" when the name says nothing about the business.
func companyCategory(company string) string {
	// What follows is the branch, whose words are about a place: "誠品生活股份有限公司台北捷運店".
	name, _, _ := strings.Cut(company, textutil.CompanySuffix)
	return hintedCategory(name, companyHints)
}
