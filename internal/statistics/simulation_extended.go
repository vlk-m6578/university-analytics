package statistics

import "sync"

type ExtendedSimulationResult struct {
	Availability
	Seed           int64                 `json:"seed"`
	BootstrapTukey *BootstrapTukeyResult `json:"bootstrap_tukey"`
	Subsampling    *SubsamplingResult    `json:"subsampling"`
	Power          *PowerResult          `json:"power"`
	Sensitivity    *SensitivityResult    `json:"sensitivity"`
	MethodsCompare *MethodsCompareResult `json:"methods_compare"`
	Threshold      *ThresholdResult      `json:"threshold"`
}

// SimulateExtended runs all budget-importance simulations. Returns nil when
// the budget or paid group has fewer than two respondents.
func SimulateExtended(responses []map[string]string) *ExtendedSimulationResult {
	groups := budgetGroups(responses)
	if !enoughForComparison(groups) {
		return nil
	}
	res := &ExtendedSimulationResult{Seed: simulationSeed}
	if _, ok := keyPairTukeyP(groups); !ok {
		res.Reason = noVariation
		return res
	}
	res.Available = true
	var wg sync.WaitGroup
	for _, run := range []func(){
		func() { res.BootstrapTukey = bootstrapTukey(simulationRNG(0), groups) },
		func() { res.Subsampling = subsampling(simulationRNG(2), groups) },
		func() { res.Power = power(simulationRNG(4), groups) },
		func() { res.Sensitivity = sensitivity(simulationRNG(6), groups) },
		func() { res.MethodsCompare = methodsCompare(simulationRNG(8), groups) },
		func() { res.Threshold = threshold(simulationRNG(10), groups) },
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			run()
		}()
	}
	wg.Wait()
	return res
}
