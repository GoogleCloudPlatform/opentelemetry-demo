// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"cloud.google.com/go/monitoring/apiv3/v2/monitoringpb"
	"google.golang.org/api/iterator"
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

type stubTimeSeriesIterator struct {
	items []*monitoringpb.TimeSeries
	err   error
	idx   int
}

func (s *stubTimeSeriesIterator) Next() (*monitoringpb.TimeSeries, error) {
	if s.idx < len(s.items) {
		item := s.items[s.idx]
		s.idx++
		return item, nil
	}
	if s.err != nil {
		return nil, s.err
	}
	return nil, iterator.Done
}

func TestVerifyMetricsWithLister(t *testing.T) {
	const (
		project  = "test-project"
		targetNS = "otel-demo-pr-333"
	)

	t.Run("accumulates errors across metric queries when none match", func(t *testing.T) {
		errFirst := errors.New("permission denied")
		errSecond := errors.New("deadline exceeded")

		err := verifyMetricsWithLister(context.Background(), project, targetNS, func(_ context.Context, req *monitoringpb.ListTimeSeriesRequest) timeSeriesIterator {
			switch {
			case strings.Contains(req.Filter, "demo.recommendation.requests") && strings.Contains(req.Filter, "resource.labels.namespace"):
				return &stubTimeSeriesIterator{err: errFirst}
			case strings.Contains(req.Filter, "target_info") && !strings.Contains(req.Filter, "resource.labels.namespace"):
				return &stubTimeSeriesIterator{err: errSecond}
			default:
				return &stubTimeSeriesIterator{}
			}
		})
		if err == nil {
			t.Fatal("verifyMetricsWithLister() = nil, want error")
		}
		if !errors.Is(err, errFirst) {
			t.Errorf("error %q does not wrap first error %q", err, errFirst)
		}
		if !errors.Is(err, errSecond) {
			t.Errorf("error %q does not wrap second error %q", err, errSecond)
		}
	})

	t.Run("succeeds when a later metric matches after earlier errors", func(t *testing.T) {
		errFirst := errors.New("metric descriptor not found")
		matchedTS := &monitoringpb.TimeSeries{
			Resource: &monitoredrespb.MonitoredResource{
				Labels: map[string]string{"namespace": targetNS},
			},
		}

		err := verifyMetricsWithLister(context.Background(), project, targetNS, func(_ context.Context, req *monitoringpb.ListTimeSeriesRequest) timeSeriesIterator {
			if strings.Contains(req.Filter, "demo.recommendation.requests") {
				return &stubTimeSeriesIterator{err: errFirst}
			}
			if strings.Contains(req.Filter, "demo.ad.requests") {
				return &stubTimeSeriesIterator{items: []*monitoringpb.TimeSeries{matchedTS}}
			}
			return &stubTimeSeriesIterator{}
		})
		if err != nil {
			t.Fatalf("verifyMetricsWithLister() = %v, want nil", err)
		}
	})

	t.Run("returns no metrics found when queries return empty without errors", func(t *testing.T) {
		err := verifyMetricsWithLister(context.Background(), project, targetNS, func(_ context.Context, _ *monitoringpb.ListTimeSeriesRequest) timeSeriesIterator {
			return &stubTimeSeriesIterator{}
		})
		if err == nil {
			t.Fatal("verifyMetricsWithLister() = nil, want error")
		}
		if want := "no metrics found for namespace " + targetNS; err.Error() != want {
			t.Fatalf("verifyMetricsWithLister() error = %q, want %q", err.Error(), want)
		}
	})
}
