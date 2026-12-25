package report

import (
	"slices"
	"strings"
	"time"

	"github.com/Hedronite/scry/internal/exitcode"
)

// maxErrorLen bounds the message carried in Document.Error (schema maxLength).
const maxErrorLen = 400

// Build turns raw evidence into a scry.status/v0 document. Severity is absent
// whenever the cluster could not be observed, so no consumer can ingest a false
// RED from a config, auth or TLS failure.
func Build(obs Observation, now time.Time) Document {
	doc := Document{
		Schema:      SchemaV0,
		GeneratedAt: Timestamp{now},
		ValidFor:    DefaultValidFor,
		Cluster:     obs.Cluster,
		Server:      obs.Server,
		Apiserver:   obs.Apiserver,
		Readyz:      obs.Readyz,
		Nodes:       obs.Nodes,
	}

	failure := obs.Failure
	if failure == nil && obs.Apiserver.Result == Unknown {
		// Defensive: an unknown result without a typed cause would otherwise
		// become an observed document with no evidence behind it.
		failure = exitcode.New(exitcode.HTTPUnresponsive,
			"the apiserver connected but gave no usable answer")
	}
	if failure != nil {
		doc.Observed = false
		doc.Error = &ErrorBody{Code: failure.Reason, Message: clampMessage(failure.Message)}
		doc.Reasons = []exitcode.Reason{failure.Reason}
		return doc
	}

	doc.Observed = true
	doc.Severity, doc.Reasons = verdict(obs)
	return doc
}

type verdictState struct {
	severity Severity
	reasons  []exitcode.Reason
}

func (v *verdictState) worse(s Severity, r exitcode.Reason) {
	v.severity = maxSeverity(v.severity, s)
	if slices.Contains(v.reasons, r) {
		return
	}
	v.reasons = append(v.reasons, r)
}

// verdict applies the expected-dark table and the readiness rules (spec 5).
func verdict(obs Observation) (Severity, []exitcode.Reason) {
	if obs.Apiserver.Result == Down {
		if obs.Cluster.Expected == Dark {
			// Dark on purpose is a normal state, not an error.
			return Green, []exitcode.Reason{exitcode.ExpectedDark}
		}
		return Red, []exitcode.Reason{exitcode.ApiserverDown}
	}

	state := verdictState{severity: Green}
	if obs.Readyz != nil && !obs.Readyz.OK {
		state.worse(Red, exitcode.ReadyzFailed)
	}
	if obs.Nodes != nil {
		applyNodes(&state, *obs.Nodes)
	}
	return state.severity, state.reasons
}

func applyNodes(state *verdictState, nodes Nodes) {
	if nodes.Total == 0 {
		state.worse(Red, exitcode.NoNodes)
		return
	}
	// Ready is the count that matters; a node whose Ready condition is
	// Unknown reports no verdict, so it is neither ready nor failed.
	ready, netUnavail := nodeReadiness(nodes.Items)
	switch {
	case ready == 0:
		// Every node is not ready or not reporting: nothing can run.
		state.worse(Red, exitcode.NodeNotReady)
	case ready < len(nodes.Items):
		state.worse(Yellow, exitcode.NodeNotReady)
	default:
	}
	if netUnavail {
		state.worse(Yellow, exitcode.NetworkUnavailable)
	}
}

func nodeReadiness(items []Node) (ready int, netUnavail bool) {
	for _, node := range items {
		if node.Ready {
			ready++
		}
		if node.NetworkUnavailable {
			netUnavail = true
		}
	}
	return ready, netUnavail
}

func maxSeverity(a, b Severity) Severity {
	switch {
	case a == Red || b == Red:
		return Red
	case a == Yellow || b == Yellow:
		return Yellow
	default:
		return Green
	}
}

// clampMessage bounds a printable message for the schema.
func clampMessage(message string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, message)
	cleaned = strings.TrimSpace(cleaned)
	if len(cleaned) > maxErrorLen {
		cleaned = cleaned[:maxErrorLen]
	}
	return cleaned
}
