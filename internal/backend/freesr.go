package backend

import (
	"io"

	"hsractionsequence/internal/collab"
	"hsractionsequence/internal/freesr"
	"hsractionsequence/internal/gamedata"
)

func (service *Service) importFreeSR(req *request, input io.Reader, data *gamedata.DamageMetadata) error {
	affixes, err := service.affixes()
	if err != nil {
		return err
	}
	data, err = collab.Metadata(data)
	if err != nil {
		return err
	}
	profiles, err := freesr.ReadProfiles(input, affixes, data, []string{"1514", "1515", "1217", "8007"})
	if err != nil {
		return err
	}
	ellen, astra := profiles["1514"], profiles["1515"]
	huo, memory := profiles["1217"], profiles["8007"]
	panel := func(p freesr.Profile) collab.Panel {
		return collab.Panel{Rank: p.Rank, Attack: p.Attack, CritRate: p.CritRate, CritDamage: p.CritDamage, DamageBonus: p.DamageBonus,
			BaseAttack: &p.BaseAttack, Sets: p.Sets, Cone: p.Cone, Superimpose: p.Superimpose}
	}
	energy := func(cid string, p freesr.Profile) float64 {
		if p.Energy != nil {
			return *p.Energy
		}
		return float64(data.Characters[cid].UltimateCost) / 2
	}
	req.Config.Ellen, req.Config.Astra = panel(ellen), panel(astra)
	s := req.Search
	s.EllenSpeed, s.EllenBaseSpeed, s.EllenEnergyRegen, s.EllenTechnique = ellen.Speed, ellen.BaseSpeed, ellen.EnergyRegen, ellen.Technique
	s.AstraSpeed, s.AstraBaseSpeed, s.AstraEnergyRegen, s.AstraTechnique = astra.Speed, astra.BaseSpeed, astra.EnergyRegen, astra.Technique
	s.EllenInitialEnergy, s.AstraInitialEnergy = energy("1514", ellen), energy("1515", astra)
	s.Huohuo = &collab.Huohuo{Panel: panel(huo), HP: huo.HP, Speed: huo.Speed, BaseSpeed: huo.BaseSpeed, EnergyRegen: huo.EnergyRegen,
		InitialEnergy: huo.Energy, Rank: huo.Rank, Enhanced: huo.Enhanced}
	s.Memory = &collab.MemoryTrailblazer{Panel: panel(memory), Speed: memory.Speed, BaseSpeed: memory.BaseSpeed, EnergyRegen: memory.EnergyRegen,
		InitialEnergy: memory.Energy, Rank: memory.Rank, Technique: memory.Technique}
	return nil
}
