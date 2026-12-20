package facade

type State struct {
	Snapshot                        string
	Availability, Reason, Model, ID string
	Probability                     *float64
	Threshold                       float64
	Above                           bool
}
