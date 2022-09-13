package poker

import (
	"fmt"
	"maps"
)

func resumeTraining(conf TrainConfig) (Model, error) {
	model := Model{conf.Revision, conf.Seed, conf.Hands, make(map[string]Head, len(profiles))}
	if conf.Resume == nil {
		return model, nil
	}
	prior := conf.Resume
	if prior.Revision != conf.Revision || prior.Seed != conf.Seed || prior.Hands != conf.Hands {
		return Model{}, fmt.Errorf("training progress belongs to a different policy, seed or workload")
	}
	missing := false
	for _, profile := range profiles {
		head, found := prior.Heads[profile.ID]
		if !found {
			missing = true
			continue
		}
		if missing {
			return Model{}, fmt.Errorf("training progress skips an earlier profile before %s", profile.ID)
		}
		if err := validateHead(profile.ID, head); err != nil {
			return Model{}, err
		}
		model.Heads[profile.ID] = head
	}
	if len(model.Heads) != len(prior.Heads) {
		return Model{}, fmt.Errorf("training progress includes unknown profiles")
	}
	return model, nil
}

func finishTrainingProfile(conf TrainConfig, model Model, id string, head Head) error {
	if err := validateHead(id, head); err != nil {
		return err
	}
	model.Heads[id] = head
	if conf.Progress == nil {
		return nil
	}
	model.Heads = maps.Clone(model.Heads)
	return conf.Progress(model)
}
