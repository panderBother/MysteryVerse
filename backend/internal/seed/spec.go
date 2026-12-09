package seed

const (
	DemoSeedVersion = "1.0.0"
	DemoSourceKind  = "system_seed"
	DemoPublicSlug  = "mv-demo-first-case"

	DemoOwnerUserID         = "01M8GQGHXF2Y1MWM8A7MW6ZYYH"
	DemoOwnerProfileID      = "01M8GQGJ9EMAW9448PNKQF8AW4"
	DemoRuleTemplateID      = "01M8GQGJ9MXDHRTPNGJ2HC2W5X"
	DemoScriptID            = "01M8GQGJ9N7M5FJ5KDQEMEPBE8"
	DemoScriptVersionID     = "01M8GQGJA128VTV6YANV7T3D75"
	DemoChapterID           = "01M8GQGJA54S1EFB3FJD5SKVWS"
	DemoReadPhaseID         = "01M8GQGJA62XMBFDHPKYHWKW01"
	DemoOpeningPhaseID      = "01M8GQGJA7P9WV7D69YPZM54YW"
	DemoSearchPhaseID       = "01M8GQGJA8K3EFMD8VEFFGNZNP"
	DemoVotePhaseID         = "01M8GQGJA8EZH98VRD65NGTNH1"
	DemoKillerCharacterID   = "01M8GQGJA9X8J8FV38K7QA5QTC"
	DemoCivilianCharID      = "01M8GQGJAAHCH1F4ZHWEP5MWAY"
	DemoClueID              = "01M8GQGJAB3JSQWZEPDFJATH5C"
	DemoSecondClueID        = "01M8GQGJAB3JSQWZEPDFJATH5D"
	DemoSearchPointID       = "01M8GQGJAB268F17P52QPYYB0X"
	DemoSecondSearchPointID = "01M8GQGJAB268F17P52QPYYB0Y"
	DemoPublicationID       = "01M8GQGJACGSJ40QZ19TSBQCZ0"

	DemoOwnerPublicNo = "MV-SYSTEM"
	DemoTemplateKey   = "system-seed-murder-demo-v1"
	DemoLockName      = "mysteryverse:seed:demo-first-case:v1"
	DemoPublication   = "system-seed:mv-demo-first-case:public"
)

type phaseSpec struct {
	ID             string
	Key            string
	Type           string
	Sequence       int
	Title          string
	AllowedActions []string
	FallbackAction string
}

type characterSpec struct {
	ID          string
	Key         string
	DisplayName string
	Public      string
	Goals       []string
	SortOrder   int
}

var demoPhases = []phaseSpec{
	{
		ID:             DemoReadPhaseID,
		Key:            "read",
		Type:           "read",
		Sequence:       1,
		Title:          "阅读角色档案",
		AllowedActions: []string{"reading_complete"},
		FallbackAction: "advance_to_opening",
	},
	{
		ID:             DemoOpeningPhaseID,
		Key:            "opening",
		Type:           "opening",
		Sequence:       2,
		Title:          "开场陈述",
		AllowedActions: []string{"advance_phase"},
		FallbackAction: "advance_to_search",
	},
	{
		ID:             DemoSearchPhaseID,
		Key:            "search",
		Type:           "search",
		Sequence:       3,
		Title:          "雾港搜证",
		AllowedActions: []string{"search", "advance_phase"},
		FallbackAction: "advance_to_vote",
	},
	{
		ID:             DemoVotePhaseID,
		Key:            "vote",
		Type:           "vote",
		Sequence:       4,
		Title:          "最终指认",
		AllowedActions: []string{"vote"},
		FallbackAction: "settle",
	},
}

var demoCharacters = []characterSpec{
	{
		ID:          DemoKillerCharacterID,
		Key:         "killer",
		DisplayName: "林舟",
		Public:      "雾港货站的值夜人，对最后一班船的装卸记录异常熟悉。",
		Goals:       []string{"避开对自己的指认", "解释你在码头停留的原因"},
		SortOrder:   1,
	},
	{
		ID:          DemoCivilianCharID,
		Key:         "civilian",
		DisplayName: "许岚",
		Public:      "临时登船的记者，正在调查雾港货站多年未解的失踪案。",
		Goals:       []string{"找出撕毁船票的人", "还原最后一班船的时间线"},
		SortOrder:   2,
	},
}

type clueSpec struct {
	ID           string
	Key          string
	Title        string
	PublicText   string
	RelatedFacts []string
	SortOrder    int
}

var demoClues = []clueSpec{
	{
		ID:           DemoClueID,
		Key:          "torn_ticket",
		Title:        "被撕掉的船票",
		PublicText:   "票根上的登船时间被划掉，只剩下一枚属于值夜人的铜扣。",
		RelatedFacts: []string{"登船时间被人为修改"},
		SortOrder:    1,
	},
	{
		ID:           DemoSecondClueID,
		Key:          "dock_ledger",
		Title:        "装卸记录残页",
		PublicText:   "残页显示最后一班船提前开始装载，记录底部被水渍晕开。",
		RelatedFacts: []string{"最后一班船的装载顺序与记录不一致"},
		SortOrder:    2,
	},
}

type searchPointSpec struct {
	ID          string
	Key         string
	Title       string
	Description string
	SortOrder   int
	ClueID      string
}

var demoSearchPoints = []searchPointSpec{
	{
		ID:          DemoSearchPointID,
		Key:         "captain_drawer",
		Title:       "船长室抽屉",
		Description: "抽屉没有上锁，里面残留着潮湿的票根碎屑。",
		SortOrder:   1,
		ClueID:      DemoClueID,
	},
	{
		ID:          DemoSecondSearchPointID,
		Key:         "dock_ledger_cabinet",
		Title:       "码头记录柜",
		Description: "记录柜里保留着装卸员的纸质底单，有一页明显缺失后又被补回。",
		SortOrder:   2,
		ClueID:      DemoSecondClueID,
	},
}
