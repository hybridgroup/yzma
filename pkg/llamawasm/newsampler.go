//go:build js && wasm

package llamawasm

import "math"

// DefaultSeed is the seed that makes llama.cpp pick a random one.
const DefaultSeed = 0xFFFFFFFF

// SamplerType selects a sampler for [NewSampler].
type SamplerType int32

const (
	SamplerTypeNone        SamplerType = 0
	SamplerTypeDry         SamplerType = 1
	SamplerTypeTopK        SamplerType = 2
	SamplerTypeTopP        SamplerType = 3
	SamplerTypeMinP        SamplerType = 4
	SamplerTypeTypicalP    SamplerType = 6
	SamplerTypeTemperature SamplerType = 7
	SamplerTypeXTC         SamplerType = 8
	SamplerTypeInfill      SamplerType = 9
	SamplerTypePenalties   SamplerType = 10
	SamplerTypeTopNSigma   SamplerType = 11
	SamplerTypeAdaptiveP   SamplerType = 12
	SamplerTypeLogitBias   SamplerType = 13
)

var (
	// DefaultSamplers is the list of default samplers to use in a sampling chain.
	DefaultSamplers = []SamplerType{
		SamplerTypeLogitBias,
		SamplerTypePenalties,
		SamplerTypeDry,
		SamplerTypeTopNSigma,
		SamplerTypeTopK,
		SamplerTypeTypicalP,
		SamplerTypeTopP,
		SamplerTypeMinP,
		SamplerTypeXTC,
		SamplerTypeTemperature,
	}
)

// resolveDryPenaltyLastN maps -1, which means the context size, to nCtx.
func resolveDryPenaltyLastN(lastN, nCtx int32) int32 {
	if lastN < 0 {
		return max(nCtx, 0)
	}

	return lastN
}

// NewSampler creates a new sampling chain.
// The samplers parameter is a list of SamplerType values to include in the chain.
// The samplers are added in the order they appear in the list.
// The distribution sampler is always added last, or the Adaptive-P sampler
// when the list has SamplerTypeAdaptiveP.
// When params.Mirostat is 1 or 2, the list is ignored and the chain is
// temperature then Mirostat, as in llama.cpp.
// If the model or params is nil, the samplers list is empty, or params.Mirostat
// is not 0, 1 or 2, a zero Sampler is returned.
func NewSampler(model Model, samplers []SamplerType, params *SamplerParams) Sampler {
	var sampler Sampler
	if !Loaded() || model == 0 || len(samplers) == 0 || params == nil {
		return sampler
	}
	if params.Mirostat < 0 || params.Mirostat > 2 {
		return sampler
	}
	vocab := ModelGetVocab(model)
	nTokens := VocabNTokens(vocab)
	nCtxTrain := ModelNCtxTrain(model)

	chainParams := SamplerChainDefaultParams()
	chainParams.NoPerf = 0
	if params.NoPerf {
		chainParams.NoPerf = 1
	}
	sampler = SamplerChainInit(chainParams)

	if params.IgnoreEos {
		var eog []Token
		var biases []float32
		for i := range nTokens {
			if VocabIsEOG(vocab, Token(i)) {
				eog = append(eog, Token(i))
				biases = append(biases, float32(math.Inf(-1)))
			}
		}
		if len(eog) > 0 {
			SamplerChainAdd(sampler, SamplerInitLogitBias(nTokens, eog, biases))
		}
	}

	switch params.Mirostat {
	case 1:
		SamplerChainAdd(sampler, SamplerInitTemp(params.Temp))
		SamplerChainAdd(sampler, SamplerInitMirostat(nTokens, params.Seed, params.MirostatTau, params.MirostatEta, 100))
		return sampler
	case 2:
		SamplerChainAdd(sampler, SamplerInitTemp(params.Temp))
		SamplerChainAdd(sampler, SamplerInitMirostatV2(params.Seed, params.MirostatTau, params.MirostatEta))
		return sampler
	}

	// Samplers keep at least this many candidates. The C parameter is an
	// unsigned size_t where 0 means no floor, so treat any non-positive
	// MinKeep as 0.
	minKeep := uint32(0)
	if params.MinKeep > 0 {
		minKeep = uint32(params.MinKeep)
	}

	adaptiveP := false
	for _, samplerType := range samplers {
		switch samplerType {
		case SamplerTypeLogitBias:
			// The EOG bias for IgnoreEos is already first in the chain.

		case SamplerTypeDry:
			dry := SamplerInitDry(vocab, params.DryMultiplier, params.DryBase, params.DryAllowedLength,
				resolveDryPenaltyLastN(params.DryPenaltyLastN, nCtxTrain), params.DrySequenceBreakers)
			SamplerChainAdd(sampler, dry)

		case SamplerTypeTopK:
			topK := SamplerInitTopK(params.TopK)
			SamplerChainAdd(sampler, topK)

		case SamplerTypeTopP:
			topP := SamplerInitTopP(params.TopP, minKeep)
			SamplerChainAdd(sampler, topP)

		case SamplerTypeMinP:
			minP := SamplerInitMinP(params.MinP, minKeep)
			SamplerChainAdd(sampler, minP)

		case SamplerTypeTypicalP:
			typical := SamplerInitTypical(params.TypP, minKeep)
			SamplerChainAdd(sampler, typical)

		case SamplerTypeTemperature:
			temp := SamplerInitTempExt(params.Temp, params.DynatempRange, params.DynatempExponent)
			SamplerChainAdd(sampler, temp)

		case SamplerTypeXTC:
			xtc := SamplerInitXTC(params.XTCProbability, params.XTCThreshold, minKeep, params.Seed)
			SamplerChainAdd(sampler, xtc)

		case SamplerTypeInfill:
			SamplerChainAdd(sampler, SamplerInitInfill(vocab))

		case SamplerTypePenalties:
			penalties := SamplerInitPenalties(nTokens, params.PenaltyLastN,
				params.PenaltyRepeat, params.PenaltyFreq, params.PenaltyPresent)
			SamplerChainAdd(sampler, penalties)

		case SamplerTypeTopNSigma:
			topNSigma := SamplerInitTopNSigma(params.TopNSigma)
			SamplerChainAdd(sampler, topNSigma)

		case SamplerTypeAdaptiveP:
			// Adaptive-P selects the token like dist, so it goes last.
			adaptiveP = true
		}
	}

	if adaptiveP {
		SamplerChainAdd(sampler, SamplerInitAdaptiveP(params.AdaptiveTarget, params.AdaptiveDecay, params.Seed))
	} else {
		SamplerChainAdd(sampler, SamplerInitDist(params.Seed))
	}

	return sampler
}

// SamplerParams holds the parameters for creating samplers.
type SamplerParams struct {
	Seed                uint32
	MinKeep             int32
	TopK                int32
	TopP                float32
	MinP                float32
	XTCProbability      float32
	XTCThreshold        float32
	TypP                float32
	Temp                float32
	DynatempRange       float32
	DynatempExponent    float32
	PenaltyLastN        int32
	PenaltyRepeat       float32
	PenaltyFreq         float32
	PenaltyPresent      float32
	DryMultiplier       float32
	DryBase             float32
	DryAllowedLength    int32
	DryPenaltyLastN     int32
	Mirostat            int32
	TopNSigma           float32
	MirostatTau         float32
	MirostatEta         float32
	AdaptiveTarget      float32
	AdaptiveDecay       float32
	IgnoreEos           bool
	NoPerf              bool
	DrySequenceBreakers []string
}

// DefaultSamplerParams returns the default sampler parameters.
func DefaultSamplerParams() *SamplerParams {
	return &SamplerParams{
		Seed: DefaultSeed,
		// 0 = disabled, otherwise samplers should return at least min_keep tokens
		MinKeep: 0,
		// <= 0 to use vocab size
		TopK: 40,
		// 1.0 = disabled
		TopP: 0.95,
		// 0.0 = disabled
		MinP: 0.05,
		// 0.0 = disabled
		XTCProbability: 0.0,
		// > 0.5 disables XTC
		XTCThreshold: 0.1,
		// typical_p, 1.0 = disabled
		TypP: 1.0,
		// <= 0.0 to sample greedily, 0.0 to not output probabilities
		Temp: 0.8,
		// 0.0 = disabled
		DynatempRange: 0.0,
		// controls how entropy maps to temperature in dynamic temperature sampler
		DynatempExponent: 1.0,
		// last n tokens to penalize (0 or negative = disable penalty)
		PenaltyLastN: 64,
		// 1.0 = disabled
		PenaltyRepeat: 1.0,
		// 0.0 = disabled
		PenaltyFreq: 0.0,
		// 0.0 = disabled
		PenaltyPresent: 0.0,
		// 0.0 = disabled;      DRY repetition penalty for tokens extending repetition:
		DryMultiplier: 0.0,
		// 0.0 = disabled;      multiplier * base ^ (length of sequence before token - allowed length)
		DryBase: 1.75,
		// tokens extending repetitions beyond this receive penalty
		DryAllowedLength: 2,
		// how many tokens to scan for repetitions (0 = disable penalty, -1 = trained context size)
		DryPenaltyLastN: -1,
		// 0 = disabled, 1 = mirostat, 2 = mirostat 2.0
		Mirostat: 0,
		// -1.0 = disabled
		TopNSigma: -1.0,
		// target entropy
		MirostatTau: 5.0,
		// learning rate
		MirostatEta: 0.1,
		// Adaptive-P target probability, negative = disabled
		AdaptiveTarget: -1.0,
		// Adaptive-P decay, history is about 1/(1-decay) tokens
		AdaptiveDecay: 0.90,
		// if true, give every EOG token a -Inf logit bias
		IgnoreEos: false,
		// disable performance metrics
		NoPerf: false,
		// default sequence breakers for DRY
		DrySequenceBreakers: []string{"\n", ":", "\"", "*"},
	}
}
