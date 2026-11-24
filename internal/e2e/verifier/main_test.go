// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"cloud.google.com/go/monitoring/apiv3/v2/monitoringpb"
	metricpb "google.golang.org/genproto/googleapis/api/metric"
	monitoredrespb "google.golang.org/genproto/googleapis/api/monitoredres"
)

func TestMatchesTimeSeries(t *testing.T) {
	const targetNS = "otel-demo-pr-333"

	tests := []struct {
		name string
		ts   *monitoringpb.TimeSeries
		want bool
	}{
		{
			name: "matches resource namespace label",
			ts: &monitoringpb.TimeSeries{
				Resource: &monitoredrespb.MonitoredResource{
					Labels: map[string]string{"namespace": targetNS},
				},
			},
			want: true,
		},
		{
			name: "matches fallback resource label value when namespace is empty",
			ts: &monitoringpb.TimeSeries{
				Resource: &monitoredrespb.MonitoredResource{
					Labels: map[string]string{"namespace_name": targetNS},
				},
			},
			want: true,
		},
		{
			name: "matches fallback metric label value when namespace is empty",
			ts: &monitoringpb.TimeSeries{
				Resource: &monitoredrespb.MonitoredResource{
					Labels: map[string]string{"cluster": "test-cluster"},
				},
				Metric: &metricpb.Metric{
					Labels: map[string]string{"exported_namespace": targetNS},
				},
			},
			want: true,
		},
		{
			name: "does not fallback to metric label when resource namespace belongs to another namespace",
			ts: &monitoringpb.TimeSeries{
				Resource: &monitoredrespb.MonitoredResource{
					Labels: map[string]string{"namespace": "other-ns"},
				},
				Metric: &metricpb.Metric{
					Labels: map[string]string{"exported_namespace": targetNS},
				},
			},
			want: false,
		},
		{
			name: "matches job equal to namespace",
			ts: &monitoringpb.TimeSeries{
				Resource: &monitoredrespb.MonitoredResource{
					Labels: map[string]string{"job": targetNS},
				},
			},
			want: true,
		},
		{
			name: "matches job with namespace slash prefix",
			ts: &monitoringpb.TimeSeries{
				Resource: &monitoredrespb.MonitoredResource{
					Labels: map[string]string{"job": targetNS + "/frontend"},
				},
			},
			want: true,
		},
		{
			name: "does not match job with partial prefix",
			ts: &monitoringpb.TimeSeries{
				Resource: &monitoredrespb.MonitoredResource{
					Labels: map[string]string{"job": targetNS + "-other/frontend"},
				},
			},
			want: false,
		},
		{
			name: "handles nil timeseries",
			ts:   nil,
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := matchesTimeSeries(tc.ts, targetNS); got != tc.want {
				t.Fatalf("matchesTimeSeries() = %v, want %v", got, tc.want)
			}
		})
	}
}
