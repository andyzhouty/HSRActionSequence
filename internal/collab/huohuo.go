package collab

import (
	"fmt"
	"math"

	"hsractionsequence/internal/gamedata"
)

const huohuoID = "1217"

type Huohuo struct {
	Panel
	HP            float64  `json:"hp"`
	Speed         float64  `json:"speed"`
	BaseSpeed     float64  `json:"baseSpeed"`
	EnergyRegen   float64  `json:"energyRegen,omitempty"`
	InitialEnergy *float64 `json:"initialEnergy,omitempty"`
	Rank          int      `json:"rank,omitempty"`
	Enhanced      bool     `json:"enhanced,omitempty"`
}

type huohuoKit struct {
	panel                                                               Panel
	hp, speed, baseSpeed, regen, start, cap                             float64
	openingEnergy, wardEnergy, basic, basicEnergy, skillEnergy, qEnergy float64
	speedBonus, teamEnergy                                              float64
	attackRatio                                                         [4]float64
	attackTurns, openingTurns, skillTurns                               int
	enhanced                                                            bool
}

type huohuoState struct {
	energy      float64
	blessing    int
	attackBuff  [4]bool
	attackUntil [4]int
}

func loadHuohuo(data *gamedata.DamageMetadata, input *Huohuo, allyCaps [3]float64) (*huohuoKit, error) {
	if input == nil {
		return nil, nil
	}
	h := *input
	if h.BaseSpeed == 0 {
		h.BaseSpeed = 98
	}
	if !(h.Speed > 0 && h.Speed <= 1000 && h.BaseSpeed > 0 && h.BaseSpeed <= 1000 && h.EnergyRegen >= 0 && h.EnergyRegen <= 1) ||
		!(h.HP > 0 && !math.IsInf(h.HP, 0)) || h.Rank < 0 || h.Rank > 1 {
		return nil, fmt.Errorf("invalid Huohuo HP, speed, energy regeneration or rank")
	}
	for _, value := range []float64{h.CritRate, h.CritDamage, h.DamageBonus} {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, fmt.Errorf("invalid Huohuo damage panel")
		}
	}
	if h.CritDamage < 0 {
		return nil, fmt.Errorf("invalid Huohuo crit damage")
	}
	c := data.Characters[huohuoID]
	k := &huohuoKit{panel: h.Panel, hp: h.HP, speed: h.Speed, baseSpeed: h.BaseSpeed, regen: h.EnergyRegen,
		cap: float64(c.UltimateCost), enhanced: h.Enhanced}
	k.start = k.cap / 2
	if h.InitialEnergy != nil {
		k.start = *h.InitialEnergy
	}
	if !(k.cap > 0 && k.start >= 0 && k.start <= k.cap) {
		return nil, fmt.Errorf("invalid Huohuo energy")
	}
	a, err := data.Skill(huohuoID, "01", 6, 1)
	if err != nil {
		return nil, err
	}
	q, err := data.Skill(huohuoID, "03", 10, 3)
	if err != nil {
		return nil, err
	}
	cid := huohuoID
	if h.Enhanced {
		cid = "11217"
	}
	talent, err := data.Skill(cid, "04", 10, 1)
	if err != nil {
		return nil, err
	}
	opening, err := data.Trace(cid, "101", 1)
	if err != nil {
		return nil, err
	}
	ward, err := data.Trace(huohuoID, "103", 1)
	if err != nil {
		return nil, err
	}
	k.basic, k.basicEnergy, k.skillEnergy, k.qEnergy = a[0], c.Skills["121701"].EnergyGain, c.Skills["121702"].EnergyGain, c.Skills["121703"].EnergyGain
	k.wardEnergy, k.teamEnergy, k.attackTurns = ward[0], q[0], int(q[2])
	k.openingTurns, k.skillTurns = int(opening[0]), int(talent[0])
	k.attackRatio = [4]float64{q[1], q[1], q[1], q[1]}
	if h.Enhanced {
		if len(opening) < 2 {
			return nil, fmt.Errorf("missing enhanced Huohuo opening turns")
		}
		k.openingEnergy, k.openingTurns = opening[0], int(opening[1])
		extra, err := data.Trace(cid, "103", 1)
		if err != nil {
			return nil, err
		}
		k.wardEnergy += extra[0]
		buff, err := data.Trace(cid, "102", 3)
		if err != nil {
			return nil, err
		}
		for i, cap := range allyCaps {
			if cap >= buff[1] {
				actor := i
				if i == 2 {
					actor = 3
				}
				k.attackRatio[actor] += buff[2]
			}
		}
	}
	if h.Rank == 1 {
		rank := c.Ranks["1"].Parameters
		if len(rank) < 2 {
			return nil, fmt.Errorf("missing Huohuo rank 1 parameters")
		}
		k.speedBonus = rank[0]
		k.openingTurns += int(rank[1])
		k.skillTurns += int(rank[1])
	}
	// A full refund on Q would make chained ultimates nonterminating.
	if (k.qEnergy+k.wardEnergy)*(1+k.regen) >= k.cap {
		return nil, fmt.Errorf("invalid Huohuo ultimate energy refund")
	}
	return k, nil
}

func (b *liveBattle) gainHuohuo(amount float64) {
	if b.huohuo != nil {
		before := b.huo.energy
		b.huo.energy = min(b.huohuo.cap, b.huo.energy+amount*(1+b.huohuo.regen))
		b.memEnergy(b.huo.energy - before)
	}
}

func (b *liveBattle) markValkyrie() {
	if b.equipment[2].valkyrie && b.lastValkyrie != b.turnToken {
		b.valkyrieUntil = b.turns[2] + 2
		b.lastValkyrie = b.turnToken
	}
}

func (b *liveBattle) ward(target int) {
	if b.huo.blessing > 0 {
		if target != 2 || b.huohuo.enhanced {
			b.markValkyrie()
		}
		b.gainHuohuo(b.huohuo.wardEnergy)
	}
}

func (b *liveBattle) huohuoAction(kind string) {
	k := b.huohuo
	switch kind {
	case "huohuoUltimate":
		b.huo.energy = 0
		b.ward(2)
		b.gainHuohuo(k.qEnergy)
		b.gainEnergy(k.teamEnergy*b.engine.ellenCost, k.teamEnergy*b.engine.astraCost)
		if b.memory != nil {
			b.gainMemory(k.teamEnergy * b.memory.cap)
		}
		for _, i := range []int{0, 1, 3} {
			b.huo.attackBuff[i] = true
			b.huo.attackUntil[i] = b.turns[i] + k.attackTurns
		}
		if k.enhanced {
			b.huo.blessing = k.skillTurns
		}
	case "huohuoSkill":
		b.huo.blessing = k.skillTurns
		b.markValkyrie()
		b.gainHuohuo(k.skillEnergy)
		energy := b.equipment[2].sharedEnergy
		if energy > 0 {
			b.gainEnergy(energy, energy)
			b.gainMemory(energy)
			b.gainHuohuo(energy)
		}
	case "huohuoBasic":
		b.basicStart(2)
		b.hit(2, "令旗•征风召雨", k.basic, 0, 1, true, 0)
		b.afterAttack(2, true, true, 1)
		b.gainHuohuo(k.basicEnergy)
	}
}
