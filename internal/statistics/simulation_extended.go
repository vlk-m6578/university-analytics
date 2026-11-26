package statistics

import "sync"

type ExtendedSimulationResult struct {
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
	res := &ExtendedSimulationResult{}
	var wg sync.WaitGroup
	for _, run := range []func(){
		func() { res.BootstrapTukey = BootstrapTukey(groups) },
		func() { res.Subsampling = Subsampling(groups) },
		func() { res.Power = Power(groups) },
		func() { res.Sensitivity = Sensitivity(groups) },
		func() { res.MethodsCompare = MethodsCompare(groups) },
		func() { res.Threshold = Threshold(groups) },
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
