// Package bot adapts the bot-lite JSON protocol to the Go action scheduler.
package bot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"

	"hsractionsequence/internal/sequence"
	bundled "hsractionsequence/src/data"
)

const botInputLimit = 64 * 1024
const botOutputLimit = 300000

type botRequest struct {
	Characters []botCharacter  `json:"characters"`
	Limit      *float64        `json:"limit"`
	Actions    json.RawMessage `json:"actions"`
}

type botCharacter struct {
	Name       string          `json:"name"`
	Speed      float64         `json:"speed"`
	Eidolon    botInteger      `json:"eidolon"`
	Cone       botInteger      `json:"lightcone_id"`
	Refinement *botInteger     `json:"superimpose"`
	Vonwacq    json.RawMessage `json:"vonwacq"`
	Wind       json.RawMessage `json:"wind_set"`
	Technique  json.RawMessage `json:"technique"`
}

type botAction struct {
	Actor  string          `json:"actor"`
	Turn   botInteger      `json:"action_no"`
	Skill  string          `json:"skill"`
	Target json.RawMessage `json:"target"`
}

// JSON clients can encode whole numbers as either 1 or 1.0.
type botInteger int

func (n *botInteger) UnmarshalJSON(raw []byte) error {
	var value float64
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	if math.Trunc(value) != value || value <= -(1<<31) || value >= 1<<31 {
		return fmt.Errorf("需要有效的整数")
	}
	*n = botInteger(value)
	return nil
}

type botPanel struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Speed      string `json:"speed"`
	BaseSpeed  string `json:"baseSpeed"`
	Eidolon    int    `json:"eidolon"`
	Cone       int    `json:"lc_id"`
	Refinement int    `json:"superimpose"`
	Vonwacq    bool   `json:"hasVonwacq"`
	Wind       bool   `json:"hasWindSet"`
	Dance      bool   `json:"hasDance"`
	Technique  bool   `json:"techniqueOn"`
}

type botCone struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type botSignature struct {
	Name     string  `json:"name"`
	Cone     *int    `json:"lightcone_id"`
	ConeName *string `json:"lightcone_name"`
}

type botRow struct {
	Key        string  `json:"key"`
	Name       string  `json:"name"`
	AV         float64 `json:"av"`
	Skill      string  `json:"skill"`
	Speed      float64 `json:"speed"`
	TargetKind string  `json:"target_kind,omitempty"`
	Extra      bool    `json:"extra"`
	Elation    bool    `json:"elation"`
}

type botResult struct {
	Limit       float64        `json:"limit"`
	Inputs      []botPanel     `json:"inputs"`
	Assumptions []string       `json:"assumptions"`
	Counts      map[string]int `json:"counts"`
	Actions     []botRow       `json:"actions"`
	Total       int            `json:"total_actions"`
	Truncated   bool           `json:"truncated"`
	Unapplied   []string       `json:"unapplied_actions"`
	Signatures  []botSignature `json:"signatures"`
	Warnings    []string       `json:"warnings,omitempty"`
}

type botData struct {
	cones      map[int]botCone
	signatures map[string]int
}

type Simulator struct {
	catalog sequence.Catalog
	data    botData
}

func New(catalog sequence.Catalog) (*Simulator, error) {
	data, err := readBotData()
	if err != nil {
		return nil, err
	}
	return &Simulator{catalog: catalog, data: data}, nil
}

func Bundled() (*Simulator, error) {
	characters, err := bundled.OpenSequence("characters.json")
	if err != nil {
		return nil, err
	}
	defer characters.Close()
	mechanics, err := bundled.OpenSequence("characterMechanics.json")
	if err != nil {
		return nil, err
	}
	defer mechanics.Close()
	catalog, err := sequence.ReadCatalog(characters, mechanics)
	if err != nil {
		return nil, err
	}
	return New(catalog)
}

func readBotData() (botData, error) {
	var cones struct {
		Entries []botCone `json:"lightcones"`
	}
	if err := readBotTable("lightcones.json", &cones); err != nil {
		return botData{}, err
	}
	var signatures struct {
		Entries []struct {
			CID  string `json:"cid"`
			Cone int    `json:"lightconeId"`
		} `json:"signatures"`
	}
	if err := readBotTable("signatureLightcones.json", &signatures); err != nil {
		return botData{}, err
	}
	data := botData{cones: make(map[int]botCone, len(cones.Entries)), signatures: make(map[string]int, len(signatures.Entries))}
	for _, cone := range cones.Entries {
		data.cones[cone.ID] = cone
	}
	for _, signature := range signatures.Entries {
		if _, ok := data.cones[signature.Cone]; !ok {
			return botData{}, fmt.Errorf("角色 %s 的专属光锥 %d 未收录", signature.CID, signature.Cone)
		}
		data.signatures[signature.CID] = signature.Cone
	}
	return data, nil
}

func readBotTable(name string, response any) error {
	file, err := bundled.OpenSequence(name)
	if err != nil {
		return err
	}
	defer file.Close()
	return json.NewDecoder(file).Decode(response)
}

// Axis accepts the existing bot-lite request format and runs the Go axis engine.
func (s *Simulator) Axis(in io.Reader, out io.Writer) error {
	raw, err := io.ReadAll(io.LimitReader(in, botInputLimit+1))
	if err != nil {
		return err
	}
	if len(raw) > botInputLimit {
		return fmt.Errorf("请求超过64 KiB，请缩小模拟输入")
	}
	var input botRequest
	if err := decodeStrict(raw, &input); err != nil {
		return err
	}
	settings, output, choices, err := input.prepare(s.catalog, s.data)
	if err != nil {
		return err
	}
	axis, err := sequence.Simulate(settings, s.catalog, output.Limit)
	if err != nil {
		return err
	}
	output.addAxis(axis, settings, choices)
	encoded, err := json.Marshal(output)
	if err != nil {
		return err
	}
	if len(encoded) > botOutputLimit {
		return fmt.Errorf("结果超过300 KB，请缩小模拟范围")
	}
	_, err = out.Write(append(encoded, '\n'))
	return err
}

func decodeStrict(raw []byte, value any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return fmt.Errorf("无法读取请求：%w", err)
	}
	if decoder.Decode(new(json.RawMessage)) != io.EOF {
		return fmt.Errorf("输入必须是一份 JSON 请求")
	}
	return nil
}

func (input botRequest) prepare(catalog sequence.Catalog, data botData) (sequence.Save, botResult, []string, error) {
	result := botResult{Limit: 300, Assumptions: []string{
		"未提供星魂/光锥/秘技时使用0魂、无光锥、秘技关闭；S1仅在选择光锥时有意义。",
		"速度由调用方给定；来源未说明时视为假设配速。基础速度/特殊机制来自排轴快照，不等同于同版本HVI实测。",
		"未设置技能时按引擎默认自然行动运行；单Q在指定行动后插队，AQ/EQ/QA/QE沿用核心组合语义；不验证能量、战技点、伤害或生存。",
		"只实现排轴核心已支持的光锥和角色机制；专武归属不代表完整效果已实现，不自动更换装备或搜索最优轴。",
		"额外回合、追击、忆灵和倒计时单列；counts包括这些事件，不能当作自然回合数或伤害排名。",
	}}
	hyacineToggle := false
	settings := sequence.Save{Skills: make(map[string]string), SkillTargets: make(map[string]string), Interrupts: make(map[string][]sequence.Interrupt), HyacineE2: &hyacineToggle}
	if len(input.Characters) < 1 || len(input.Characters) > 4 {
		return settings, result, nil, fmt.Errorf("需要1～4名角色")
	}
	if input.Limit != nil {
		result.Limit = *input.Limit
	}
	if result.Limit < 1 || result.Limit > 1000 {
		return settings, result, nil, fmt.Errorf("行动值超出支持范围")
	}
	byCID := make(map[string]botPanel, len(input.Characters))
	for i, character := range input.Characters {
		panel, cid, err := character.panel(i, catalog, data)
		if err != nil {
			return settings, result, nil, err
		}
		if _, exists := byCID[cid]; exists {
			return settings, result, nil, fmt.Errorf("同名角色不能重复")
		}
		byCID[cid] = panel
		result.Inputs = append(result.Inputs, panel)
		a := sequence.ScheduledCharacter(panel.ID, panel.Name, panel.Kind, character.Speed)
		a.Eidolon, a.Cone, a.Refinement = panel.Eidolon, panel.Cone, panel.Refinement
		a.Vonwacq, a.Wind, a.Technique = panel.Vonwacq, panel.Wind, panel.Technique
		settings.Characters = append(settings.Characters, a)
		signature := botSignature{Name: panel.Name}
		if id, exists := data.signatures[cid]; exists {
			cone := data.cones[id]
			signature.Cone, signature.ConeName = &cone.ID, &cone.Name
		}
		result.Signatures = append(result.Signatures, signature)
	}
	var actions []botAction
	if len(input.Actions) != 0 {
		if input.Actions[0] != '[' {
			return settings, result, nil, fmt.Errorf("actions必须是列表")
		}
		if err := decodeStrict(input.Actions, &actions); err != nil {
			return settings, result, nil, err
		}
	}
	if len(actions) > 64 {
		return settings, result, nil, fmt.Errorf("最多64个手动行动设置")
	}
	find := func(name string) (botPanel, string, bool) {
		if !botText(name, 100) {
			return botPanel{}, "", false
		}
		for cid, panel := range byCID {
			if panel.ID == name {
				return panel, cid, true
			}
		}
		cid, _, _, _, _ := catalog.LookupCharacter(name)
		panel, ok := byCID[cid]
		return panel, cid, ok
	}
	choices := make([]string, 0, len(actions))
	for _, action := range actions {
		actor, cid, ok := find(action.Actor)
		if !ok {
			return settings, result, nil, fmt.Errorf("行动者不在队伍中")
		}
		if action.Turn < 1 || action.Turn > 100 {
			return settings, result, nil, fmt.Errorf("行动序号超出支持范围")
		}
		skill, err := botSkill(action.Skill, cid)
		if err != nil {
			return settings, result, nil, err
		}
		key := actor.ID + "-" + strconv.Itoa(int(action.Turn))
		if _, exists := settings.Skills[key]; exists {
			return settings, result, nil, fmt.Errorf("同一行动设置重复")
		}
		settings.Skills[key] = skill
		if skill == "Q" {
			settings.Skills[key] = ""
			settings.Interrupts[key] = []sequence.Interrupt{{Actor: actor.ID, Timing: "after"}}
		}
		if len(action.Target) != 0 {
			var name string
			if err := json.Unmarshal(action.Target, &name); err != nil {
				return settings, result, nil, err
			}
			target, _, ok := find(name)
			if !ok {
				return settings, result, nil, fmt.Errorf("目标不在队伍中")
			}
			settings.SkillTargets[key] = target.ID
			if skill == "Q" {
				settings.SkillTargets[key+"-interrupt-0"] = target.ID
			}
		}
		choices = append(choices, key)
	}
	return settings, result, choices, nil
}

func (c botCharacter) panel(index int, catalog sequence.Catalog, data botData) (botPanel, string, error) {
	if !botText(c.Name, 100) {
		return botPanel{}, "", fmt.Errorf("角色名必须是1～100字的字符串")
	}
	cid, name, path, base, ok := catalog.LookupCharacter(c.Name)
	if !ok {
		return botPanel{}, "", fmt.Errorf("角色未收录或别名不唯一，请使用角色编号：%s", c.Name)
	}
	panel := botPanel{ID: "c" + strconv.Itoa(index+1), Name: name, Kind: "角色", Speed: formatBotSpeed(c.Speed),
		BaseSpeed: formatBotSpeed(base), Eidolon: int(c.Eidolon), Cone: int(c.Cone), Refinement: 1}
	if c.Refinement != nil {
		panel.Refinement = int(*c.Refinement)
	}
	if c.Speed < 1 || c.Speed > 1000 || c.Eidolon < 0 || c.Eidolon > 6 || panel.Refinement < 1 || panel.Refinement > 5 || c.Cone < 0 || c.Cone > 99999 {
		return botPanel{}, "", fmt.Errorf("速度、星魂、叠影或光锥编号超出支持范围")
	}
	if panel.Cone != 0 {
		cone, ok := data.cones[panel.Cone]
		if !ok {
			return botPanel{}, "", fmt.Errorf("光锥编号 %d 未收录", panel.Cone)
		}
		if cone.Path != path {
			return botPanel{}, "", fmt.Errorf("光锥 %s 与角色 %s 命途不一致", cone.Name, name)
		}
	}
	for _, option := range []struct {
		name string
		raw  json.RawMessage
		flag *bool
	}{{"vonwacq", c.Vonwacq, &panel.Vonwacq}, {"wind_set", c.Wind, &panel.Wind}, {"technique", c.Technique, &panel.Technique}} {
		switch string(option.raw) {
		case "", "false":
		case "true":
			*option.flag = true
		default:
			return botPanel{}, "", fmt.Errorf("%s必须是布尔值", option.name)
		}
	}
	return panel, cid, nil
}

func formatBotSpeed(speed float64) string { return strconv.FormatFloat(speed, 'f', -1, 64) }

func botText(text string, maxLength int) bool {
	return text != "" && len(utf16.Encode([]rune(text))) <= maxLength
}

func botSkill(input, cid string) (string, error) {
	skill := strings.ToUpper(strings.TrimSpace(input))
	if !botText(input, 8) || skill == "" {
		return "", fmt.Errorf("技能代码不正确")
	}
	if count, ok := strings.CutSuffix(skill, "E"); ok && count != "" && strings.Trim(count, "0123456789") == "" {
		if n, err := strconv.Atoi(count); err == nil && cid == "1015" && n >= 1 && n <= 5 {
			return skill, nil
		}
		return "", fmt.Errorf("连续战技数量不正确")
	}
	if strings.Trim(skill, "AEQWFMSZ") != "" {
		return "", fmt.Errorf("技能包含未知标识：%s", input)
	}
	return skill, nil
}

func (result *botResult) addAxis(axis sequence.Result, settings sequence.Save, choices []string) {
	result.Counts = make(map[string]int)
	result.Actions = make([]botRow, 0, min(100, len(axis.Actions)))
	result.Unapplied = make([]string, 0)
	result.Warnings = axis.Warnings
	names := make(map[string]string, len(result.Inputs))
	for _, panel := range result.Inputs {
		names[panel.ID] = panel.Name
	}
	seen := make(map[string]string, len(axis.Actions))
	for _, row := range axis.Actions {
		if row.CharacterID == "@av0" {
			continue
		}
		name := row.DisplayName
		if name == "" {
			name = names[row.CharacterID]
		}
		if name == "" {
			name = row.CharacterID
		}
		result.Counts[name]++
		result.Total++
		seen[row.Key] = row.Skill
		if len(result.Actions) < 100 {
			result.Actions = append(result.Actions, botRow{Key: row.Key, Name: name, AV: row.AV, Speed: row.Speed,
				Skill: row.Skill, TargetKind: row.TargetKind, Elation: row.ElationSkill,
				Extra: row.BladeExtra || row.MemeAdvance || row.OdeExtra || row.PearlExtra || row.SparxieExtra || row.ArcherExtra || row.FUA || row.Assist || row.AssistFollowUp})
		}
	}
	result.Truncated = result.Total > len(result.Actions)
	for _, key := range choices {
		skill, present := seen[key]
		if _, isInterrupt := settings.Interrupts[key]; isInterrupt && present {
			_, present = seen[key+"-interrupt-0"]
		}
		if !present || settings.Skills[key] != "" && skill == "" {
			result.Unapplied = append(result.Unapplied, key)
		}
	}
}
