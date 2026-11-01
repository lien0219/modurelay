package detection

func ClassifySource(signals SourceSignals) SourceConclusion {
	result := SourceConclusion{Level: SourceUnableToConfirm}
	if signals.ProxyOnlyHeaders {
		result.CounterEvidence = append(result.CounterEvidence, "proxy-only headers are not source proof")
	}
	if signals.Contradictory {
		result.CounterEvidence = append(result.CounterEvidence, "observed responses contain contradictory provider evidence")
	}
	if signals.Contradictory || signals.ProxyOnlyHeaders {
		result.Summary = "provider source cannot be confirmed from contradictory or proxy-only evidence"
		return result
	}
	if signals.OfficialHost && (signals.AuthorizedServiceIdentity || signals.AWSCallerIdentity || signals.AzureResourceEvidence) {
		result.Level = SourceVerifiedOfficial
		result.Summary = "official endpoint and authorized service-side identity evidence were observed"
		return result
	}
	if signals.OfficialHost && signals.ProtocolConsistent {
		result.Summary = "official endpoint and protocol are consistent, but service-side identity evidence is missing"
		result.Reasons = append(result.Reasons, "service-side identity evidence is missing")
		return result
	}
	if signals.OfficialHost && !signals.ProtocolConsistent {
		result.Summary = "official provider domain was observed, but protocol evidence is inconsistent"
		result.CounterEvidence = append(result.CounterEvidence, "official host alone cannot validate an incompatible protocol path")
		return result
	}
	if signals.ProtocolConsistent || signals.ModelNameMatches {
		result.Level = SourceCompatibleUnverified
		result.Summary = "protocol behavior is compatible, but provider source is unverified"
		result.Reasons = append(result.Reasons, "model and protocol behavior do not prove upstream ownership")
		return result
	}
	result.Summary = "provider source cannot be confirmed from the available evidence"
	result.Reasons = append(result.Reasons, "no authoritative source evidence was collected")
	return result
}
