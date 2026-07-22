package simulation

type Simulator struct {
	Fleet []*Vehicle
}

func NewSimulator(n int) *Simulator {
	return &Simulator{
		Fleet: NewFleet(n),
	}
}

func (s *Simulator) Tick() []VehicleUpdate {
	updates := make([]VehicleUpdate, len(s.Fleet))
	for i, v := range s.Fleet {
		updates[i] = v.Tick()
	}
	return updates
}
