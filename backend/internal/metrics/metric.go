package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	DeploymentsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "mini_forge_deployments_total",
			Help: "Total number of deployments, by service and status.",
		},
		[]string{"service", "status"},
	)

	DeployDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "mini_forge_deploy_duration_seconds",
			Help:    "Time taken for a deployment, by service.",
			Buckets: []float64{1, 5, 10, 30, 60, 120},
		},
		[]string{"service"},
	)

	CanaryPromotionsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "mini_forge_canary_promotions_total",
			Help: "Total canary promotions, by service and result.",
		},
		[]string{"service", "result"},
	)

	CacheRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "mini_forge_cache_requests_total",
			Help: "Total cache lookups, by result.",
		},
		[]string{"result"},
	)
)
